package live

import (
	"context"
	"errors"
	"fmt"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"

	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// ErrNoSelectedCard is returned by Store.Fighter when the player has no
// selected card: the hub closes their socket with 4003 and the page tells
// them to pick one with /select.
var ErrNoSelectedCard = errors.New("live: the player has no selected card")

// ErrBadSession is returned by Store.SessionPlayer when the session id does
// not name a live session; the hub closes the socket with 4004.
var ErrBadSession = errors.New("live: unknown or expired session")

// ErrForeignInstance is returned by Store.GuildOf when the player is not
// among the Activity instance's users: the hub closes their socket with
// 4006 and the page asks them to relaunch the Activity from Discord.
var ErrForeignInstance = errors.New("live: the player is not in this activity instance")

// Store answers the hub's questions about a connecting player and about the
// arena their guild is fighting.
type Store interface {
	// Fighter is the player as they fight: their real card with its level,
	// IV, rarity and buffs. ErrNoSelectedCard when they have none yet.
	Fighter(ctx context.Context, playerID string) (Fighter, error)
	// SessionPlayer resolves a session id — the Activity's bearer token —
	// to its player. ErrBadSession when it is unknown or expired.
	SessionPlayer(ctx context.Context, sessionID string) (string, error)
	// GuildOf resolves the Activity instance's guild ("" for a DM) after
	// checking the player is among its users. ErrForeignInstance when they
	// are not. In dev mode, an instance id dev-<guildID> names the guild
	// directly, without asking Discord.
	GuildOf(ctx context.Context, instanceID, playerID string) (string, error)
	// ActiveArena is the guild's running arena (nil when none) and when the
	// next one can appear.
	ActiveArena(ctx context.Context, guildID string) (*arenas.ArenaState, *time.Time, error)
	// Enter records the player in the arena, reusing their existing row.
	// arenas.ErrArenaOver when the arena ended, arenas.ErrNoSelectedCard
	// when they have no selected card.
	Enter(ctx context.Context, arenaID uuid.UUID, playerID string) error
	// Flush adds one batch of damage and pool growth to the arena row and
	// returns the row's truth. Damage landing after the end is dropped.
	Flush(ctx context.Context, arenaID uuid.UUID, damage map[string]int, grow int) (*arenas.FlushResult, error)
	// LoadArena reads an arena and its participants' saved damage, to
	// rebuild a fight from the row.
	LoadArena(ctx context.Context, arenaID uuid.UUID) (*arenas.ArenaState, error)
	// PlayerNames resolves player ids to display names, for the end screen.
	PlayerNames(ctx context.Context, ids []string) (map[string]string, error)
	// ActiveRun is the player's one active dungeon run, nil when they have
	// none.
	ActiveRun(ctx context.Context, playerID string) (*models.Dungeon, error)
	// RunFighter is the player as their run fights: the card the run was
	// started with, not their current selection. ErrNoSelectedCard when
	// that card no longer belongs to the player.
	RunFighter(ctx context.Context, run *models.Dungeon) (Fighter, error)
	// SaveRun keeps a run's progress and refreshes its LastSeenAt. A run
	// that already ended is left alone.
	SaveRun(ctx context.Context, id uuid.UUID, st RunState) error
	// FinishRun ends a run once, pays its loot and queues the channel's
	// result message. nil when the run already ended: nothing new to pay
	// or announce.
	FinishRun(ctx context.Context, id uuid.UUID, won bool) (*dungeons.Reward, error)
	// DungeonsLeft is how many dungeon uses the player has left this reset.
	DungeonsLeft(ctx context.Context, playerID string) (int, error)
}

// dbStore is the Store backed by the database: the session rows are the
// same models.Cookie rows the web login creates, so a token from the web
// module works here too. The Activity instances come from Discord's API
// through the activities client. jobs queues the run's result message; nil
// (tests, or a game module without a bot) skips that queueing.
type dbStore struct {
	db        *models.DB
	rand      lootkit.Source
	instances *activities.Client
	dev       bool
	jobs      *river.Client[pgx.Tx]
	refresh   func(arenaID uuid.UUID)
}

// NewDBStore builds the database-backed Store. instances asks Discord about
// the Activity instances; dev lets a local browser name a guild with an
// instance id of the shape dev-<guildID>. jobs is the River client the run
// results are queued through; nil skips it. refresh is told of every arena
// whose row a flush changed; nil skips that too.
func NewDBStore(db *models.DB, r lootkit.Source, instances *activities.Client, dev bool, jobs *river.Client[pgx.Tx], refresh func(arenaID uuid.UUID)) Store {
	return dbStore{db: db, rand: r, instances: instances, dev: dev, jobs: jobs, refresh: refresh}
}

func (s dbStore) SessionPlayer(ctx context.Context, sessionID string) (string, error) {
	if sessionID == "" {
		return "", ErrBadSession
	}

	cookie, err := s.db.Cookies.Find(ctx, sessionID)
	if err != nil {
		if models.IsNotFound(err) {
			return "", ErrBadSession
		}
		return "", fmt.Errorf("live: load session: %w", err)
	}
	if !cookie.ExpiresAt.After(time.Now()) {
		return "", ErrBadSession
	}
	player, err := s.db.Players.Find(ctx, cookie.PlayerID)
	if err != nil {
		return "", fmt.Errorf("live: load the session's player: %w", err)
	}
	if player.Suspended(time.Now()) {
		return "", ErrBadSession
	}
	return cookie.PlayerID, nil
}

func (s dbStore) Fighter(ctx context.Context, playerID string) (Fighter, error) {
	query := models.WithSelectedCard(s.db.Players.Where(ant.Eq(&models.Players.ID, playerID)))
	player, err := query.Single(ctx)
	if err != nil {
		return Fighter{}, fmt.Errorf("live: load player %s: %w", playerID, err)
	}

	card := player.SelectedCard
	if card == nil {
		return Fighter{}, ErrNoSelectedCard
	}
	def := cards.Cards[card.CardType]
	if def == nil {
		return Fighter{}, fmt.Errorf("live: unknown card type %q", card.CardType)
	}

	return Fighter{
		PlayerID: player.ID,
		Name:     player.Username,
		Card:     def,
		Level:    card.Level,
		IV:       card.EffectiveIV(),
		Rarity:   card.Rarity,
		Buffs:    card.Buffs,
	}, nil
}

// GuildOf resolves the instance through the shared activities lookup,
// mapping its foreign-instance refusal to the store's own error, the one
// the hub closes foreign sockets with.
func (s dbStore) GuildOf(ctx context.Context, instanceID, playerID string) (string, error) {
	guild, err := activities.GuildOf(ctx, s.instances, instanceID, playerID, s.dev)
	if errors.Is(err, activities.ErrForeignInstance) {
		return "", ErrForeignInstance
	}
	return guild, err
}

func (s dbStore) ActiveArena(ctx context.Context, guildID string) (*arenas.ArenaState, *time.Time, error) {
	// A DM has no guild, hence no arena: never touch a guild setting for "".
	if guildID == "" {
		return nil, nil, nil
	}
	next, err := arenas.NextArenaAt(ctx, s.db, guildID)
	if err != nil {
		return nil, nil, err
	}

	row, err := arenas.ActiveForGuild(ctx, s.db, guildID)
	if err != nil {
		return nil, nil, err
	}
	if row == nil {
		return nil, next, nil
	}

	state, err := arenas.LoadArena(ctx, s.db, row.ID)
	if err != nil {
		return nil, nil, err
	}
	return state, next, nil
}

func (s dbStore) Enter(ctx context.Context, arenaID uuid.UUID, playerID string) error {
	_, err := arenas.Enter(ctx, s.db, arenaID, playerID)
	return err
}

func (s dbStore) Flush(ctx context.Context, arenaID uuid.UUID, damage map[string]int, grow int) (*arenas.FlushResult, error) {
	res, err := arenas.Flush(ctx, s.db, s.rand, arenaID, damage, grow)
	if err == nil && res.Changed && s.refresh != nil {
		s.refresh(arenaID)
	}
	return res, err
}

func (s dbStore) LoadArena(ctx context.Context, arenaID uuid.UUID) (*arenas.ArenaState, error) {
	return arenas.LoadArena(ctx, s.db, arenaID)
}

func (s dbStore) PlayerNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	for _, id := range ids {
		player, err := s.db.Players.Where(ant.Eq(&models.Players.ID, id)).Single(ctx)
		if err != nil {
			if models.IsNotFound(err) {
				continue
			}
			return nil, fmt.Errorf("live: load player %s: %w", id, err)
		}
		out[id] = player.Username
	}
	return out, nil
}

func (s dbStore) ActiveRun(ctx context.Context, playerID string) (*models.Dungeon, error) {
	run, err := dungeons.ActiveRun(ctx, s.db, playerID)
	if err != nil {
		return nil, fmt.Errorf("live: load the active run: %w", err)
	}
	return run, nil
}

func (s dbStore) RunFighter(ctx context.Context, run *models.Dungeon) (Fighter, error) {
	card, err := s.db.Cards.Where(ant.Eq(&models.Cards.ID, run.CardID)).Single(ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return Fighter{}, ErrNoSelectedCard
		}
		return Fighter{}, fmt.Errorf("live: load the run's card %s: %w", run.CardID, err)
	}
	if card.PlayerID != run.PlayerID {
		// The card moved on: the run fights with nobody's card now.
		return Fighter{}, ErrNoSelectedCard
	}
	def := cards.Cards[card.CardType]
	if def == nil {
		return Fighter{}, fmt.Errorf("live: unknown card type %q", card.CardType)
	}

	name := run.PlayerID
	if player, err := s.db.Players.Where(ant.Eq(&models.Players.ID, run.PlayerID)).Single(ctx); err == nil {
		name = player.Username
	}

	return Fighter{
		PlayerID: run.PlayerID,
		Name:     name,
		Card:     def,
		Level:    card.Level,
		IV:       card.EffectiveIV(),
		Rarity:   card.Rarity,
		Buffs:    card.Buffs,
	}, nil
}

func (s dbStore) SaveRun(ctx context.Context, id uuid.UUID, st RunState) error {
	return dungeons.Save(ctx, s.db, id, st.Room, st.HP, st.Cleared, st.Opened, st.Taken)
}

func (s dbStore) FinishRun(ctx context.Context, id uuid.UUID, won bool) (*dungeons.Reward, error) {
	reward, err := dungeons.Finish(ctx, s.db, id, won)
	if err != nil {
		return nil, fmt.Errorf("live: finish the run: %w", err)
	}
	// A nil reward means someone else finished the run first (the abandon
	// job, or a second tab): it paid once already, so nothing is announced
	// from here.
	if reward == nil {
		return nil, nil
	}
	if s.jobs == nil {
		return reward, nil
	}
	if _, err := s.jobs.Insert(ctx, dungeons.DungeonResultArgs{RunID: id}, nil); err != nil {
		return reward, fmt.Errorf("live: queue the run's result: %w", err)
	}
	return reward, nil
}

func (s dbStore) DungeonsLeft(ctx context.Context, playerID string) (int, error) {
	player, err := s.db.Players.
		Where(ant.Eq(&models.Players.ID, playerID)).
		IncludeOne(&models.Players.Limits).
		Single(ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("live: load player %s: %w", playerID, err)
	}
	if player.Limits == nil {
		return 0, nil
	}
	return player.Limits.DungeonsLeft, nil
}

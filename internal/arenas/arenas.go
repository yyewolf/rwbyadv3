// Package arenas runs server raids against one shared Grimm boss: a boss
// appears in an active server, players fight it together in the Activity,
// and their damage feeds one shared health pool until it empties or the
// deadline passes. The live fights live in internal/live; this
// package owns the rows, the spawn and the deadline.
package arenas

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	// Duration is how long an arena runs before the deadline ends it.
	Duration = 15 * time.Minute
	// Cooldown is the quiet time between two arenas in one server.
	Cooldown = 5 * time.Hour
	// SpawnChancePct is the chance a guild message activity spawns an
	// arena, in percent.
	SpawnChancePct = 2
	// HuntCooldown and HuntSpawnChancePct replace them while a community
	// hunt counts the arenas won.
	HuntCooldown       = time.Hour
	HuntSpawnChancePct = 10
	// BossLevel is the level of the boss Grimm.
	BossLevel = 20
	// MinSharePct is the smallest share of the pool that earns loot.
	MinSharePct = 2

	// PoolBase is the boss health an arena's pool starts with, before any
	// player has dealt damage: the Activity's damage scale.
	PoolBase = 9000
	// PoolPerPlayer is how much the pool grows the first time a player
	// deals damage.
	PoolPerPlayer = 5000
)

var (
	// ErrArenaOver is returned when joining an arena that already ended.
	ErrArenaOver = errors.New("arenas: the arena is over")
)

// Deps is what the arena service reads: the arena, fight and guild setting
// rows from the database, the job client the deadline job is queued on, and
// Discord to post and redraw the arena's public message. Discord may be nil
// (tests): the message post and the refreshes are skipped.
type Deps struct {
	// Rand rolls spawns and bosses; New refuses a nil one.
	Rand    lootkit.Source
	DB      *models.DB
	Jobs    *jobs.Client
	Discord Discord
}

// Discord posts the arena's public message and redraws it. The bot's REST
// client is one.
type Discord interface {
	CreateMessage(channelID snowflake.ID, messageCreate discord.MessageCreate, opts ...rest.RequestOpt) (*discord.Message, error)
	UpdateMessage(channelID snowflake.ID, messageID snowflake.ID, message discord.MessageUpdate, opts ...rest.RequestOpt) (*discord.Message, error)
}

// Service spawns the arenas and runs their deadline. The message handler,
// the /preprod command and the timeout worker call the same code paths, so
// a spawn and a deadline behave identically.
type Service struct {
	deps Deps
}

// New builds the arena service.
func New(d Deps) *Service {
	if d.Rand == nil {
		panic("arenas: New without a random source")
	}
	return &Service{deps: d}
}

// MaxHealth is the shared pool an arena starts with.
func MaxHealth() int {
	return PoolBase
}

// pace is how often arenas spawn.
type pace struct {
	cooldown  time.Duration
	chancePct int
}

// paceAt is the pace at now: faster while a community hunt runs.
func paceAt(ctx context.Context, db *models.DB, now time.Time) (pace, error) {
	hunting, err := db.HuntOn(ctx, now)
	if err != nil {
		return pace{}, err
	}
	return paceOf(hunting), nil
}

func paceOf(hunting bool) pace {
	if hunting {
		return pace{HuntCooldown, HuntSpawnChancePct}
	}
	return pace{Cooldown, SpawnChancePct}
}

// ShouldSpawn says whether a message activity may spawn an arena: the
// toggle on, the cooldown over, and the roll under the spawn chance. roll
// is a uniform number in [0, 100).
func ShouldSpawn(s *models.GuildSetting, now time.Time, roll int, hunting bool) bool {
	p := paceOf(hunting)
	if !s.ArenasEnabled {
		return false
	}
	if s.LastArenaAt != nil && now.Sub(*s.LastArenaAt) < p.cooldown {
		return false
	}
	return roll < p.chancePct
}

// Share is one participant's loot share of a won arena.
type Share struct {
	PlayerID string
	Damage   int
	Liens    int64
	Top      bool
}

// Shares turns arena fights into loot shares: one per participant whose
// damage is at least MinSharePct of the pool, biggest first. The share's
// Liens are 100 + share × 1000.
func Shares(fights []*models.PveFight, maxHealth int) []Share {
	if maxHealth <= 0 {
		return nil
	}

	damage := make(map[string]int)
	var order []string
	for _, f := range fights {
		if f.PlayerID == "" || f.BossDamage <= 0 {
			continue
		}
		if _, ok := damage[f.PlayerID]; !ok {
			order = append(order, f.PlayerID)
		}
		damage[f.PlayerID] += f.BossDamage
	}

	var shares []Share
	for _, id := range order {
		d := damage[id]
		if d*100 < maxHealth*MinSharePct {
			continue
		}
		shares = append(shares, Share{
			PlayerID: id,
			Damage:   d,
			Liens:    100 + int64(d)*1000/int64(maxHealth),
		})
	}

	sort.SliceStable(shares, func(i, j int) bool { return shares[i].Damage > shares[j].Damage })
	for i := range shares {
		shares[i].Top = i == 0
	}
	return shares
}

// MaybeSpawn rolls for an arena spawn on a guild message activity. Spawn
// re-checks under the guild setting's row lock, so two messages racing
// spawn at most one arena. It runs in a goroutine from the message handler.
func (s *Service) MaybeSpawn(ctx context.Context, guildID, fallbackChannelID string) {
	setting, err := s.deps.DB.GuildSettingFor(ctx, guildID)
	if err != nil {
		slog.Error("could not load the guild setting for an arena spawn", "err", err, "guild_id", guildID)
		return
	}

	now := time.Now()
	hunting, err := s.deps.DB.HuntOn(ctx, now)
	if err != nil {
		slog.Error("could not read the hunt for an arena spawn", "err", err, "guild_id", guildID)
		return
	}

	if !ShouldSpawn(setting, now, lootkit.Uniform(0, 99).Int(s.deps.Rand), hunting) {
		return
	}

	if _, err := s.Spawn(ctx, guildID, fallbackChannelID); err != nil {
		slog.Error("could not spawn an arena", "err", err, "guild_id", guildID)
	}
}

// pickBoss is a random Grimm card id, preferring the Limited category half
// the time, rolled from r. v2 has ten Classic and one Limited Grimm, no
// Rare.
func pickBoss(r lootkit.Source) (string, bool) {
	var all, limited []string
	for id, def := range cards.Cards {
		if def.Type != cards.CardTypeGrimm {
			continue
		}
		all = append(all, id)
		for _, c := range def.Categories {
			if strings.EqualFold(c, "Limited") {
				limited = append(limited, id)
				break
			}
		}
	}

	if len(all) == 0 {
		return "", false
	}
	// In id order, so a seeded source picks the same boss every time.
	sort.Strings(all)
	sort.Strings(limited)
	pick := func(ids []string) lootkit.Entry[string] {
		return lootkit.OneOfBy(ids, func(string) float64 { return 1 }, lootkit.Item[string])
	}
	table := pick(all)
	if len(limited) > 0 {
		table = lootkit.OneOf(lootkit.Weight(1, pick(limited)), lootkit.Weight(1, table))
	}
	return lootkit.Roll(r, table)[0].Item, true
}

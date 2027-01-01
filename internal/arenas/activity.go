package arenas

import (
	"context"
	"errors"
	"time"

	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// ErrNoSelectedCard is returned when a player without a selected card
// enters an arena.
var ErrNoSelectedCard = errors.New("arenas: pick a card with /select first")

// ArenaState is what a live fight rebuilds itself from: the pool, the boss
// and every participant's saved damage.
type ArenaState struct {
	ID          uuid.UUID
	BossType    string
	BossLevel   int64
	MaxHealth   int
	DamageDealt int
	Status      models.ArenaStatus
	EndsAt      time.Time
	// Damage is each participant's saved boss damage, by player id.
	Damage map[string]int
}

// ActiveForGuild loads the guild's running arena: active and before its
// deadline. It returns nil, nil when none runs.
func ActiveForGuild(ctx context.Context, db *models.DB, guildID string) (*models.Arena, error) {
	a, err := db.Arenas.
		Where(ant.Eq(&models.Arenas.GuildID, guildID), ant.Eq(&models.Arenas.Status, models.ArenaActive)).
		First(ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if !time.Now().Before(a.EndsAt) {
		return nil, nil
	}
	return a, nil
}

// NextArenaAt is when the guild's next arena can appear: the cooldown after
// the last one. It returns nil when arenas are off or none ever ran.
func NextArenaAt(ctx context.Context, db *models.DB, guildID string) (*time.Time, error) {
	setting, err := db.GuildSettingFor(ctx, guildID)
	if err != nil {
		return nil, err
	}
	if !setting.ArenasEnabled || setting.LastArenaAt == nil {
		return nil, nil
	}
	p, err := paceAt(ctx, db, time.Now())
	if err != nil {
		return nil, err
	}
	next := setting.LastArenaAt.Add(p.cooldown)
	return &next, nil
}

// LoadArena reads an arena and its participants' saved damage.
func LoadArena(ctx context.Context, db *models.DB, arenaID uuid.UUID) (*ArenaState, error) {
	a, err := db.Arenas.Find(ctx, arenaID)
	if err != nil {
		return nil, err
	}

	fights, err := db.PveFights.
		Where(ant.Eq(&models.PveFights.ArenaID, &arenaID)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	damage := make(map[string]int, len(fights))
	for _, f := range fights {
		damage[f.PlayerID] += f.BossDamage
	}

	return &ArenaState{
		ID:          a.ID,
		BossType:    a.BossType,
		BossLevel:   a.BossLevel,
		MaxHealth:   a.MaxHealth,
		DamageDealt: a.DamageDealt,
		Status:      a.Status,
		EndsAt:      a.EndsAt,
		Damage:      damage,
	}, nil
}

// Enter connects a player to an arena: their existing row when they have
// one, else a fresh one carrying only their card — Activity rows have no
// turn-based engine state. The arena must still run.
func Enter(ctx context.Context, db *models.DB, arenaID uuid.UUID, playerID string) (*models.PveFight, error) {
	a, err := db.Arenas.Find(ctx, arenaID)
	if err != nil {
		return nil, err
	}
	if a.Status != models.ArenaActive || !time.Now().Before(a.EndsAt) {
		return nil, ErrArenaOver
	}

	joined, err := db.PveFights.
		Where(ant.Eq(&models.PveFights.ArenaID, &arenaID), ant.Eq(&models.PveFights.PlayerID, playerID)).
		First(ctx)
	if err == nil {
		return joined, nil
	}
	if !models.IsNotFound(err) {
		return nil, err
	}

	player, err := db.Players.Where(ant.Eq(&models.Players.ID, playerID)).Single(ctx)
	if err != nil {
		return nil, err
	}
	if player.SelectedCardID == nil {
		return nil, ErrNoSelectedCard
	}

	fight := &models.PveFight{
		PlayerID: playerID,
		CardID:   *player.SelectedCardID,
		Kind:     models.PveKindArena,
		ArenaID:  &arenaID,
		Status:   models.PveActive,
	}
	if err := db.PveFights.Insert(ctx, fight); err != nil {
		return nil, err
	}
	return fight, nil
}

// FlushResult is what one flush did: the arena's status afterwards, the
// pool it left, and the shares paid when this flush won it.
type FlushResult struct {
	Status      models.ArenaStatus
	MaxHealth   int
	DamageDealt int
	// Shares is set only when this flush ended the arena with a win.
	Shares []Share
	// Changed says the flush moved the arena's row, so its message is stale.
	Changed bool
}

// Flush adds one batch of damage to an arena's pool in one transaction: it
// locks the arena row, re-checks the status and the deadline, adds each
// player's damage to their row, grows the pool per new hitter, and ends the
// arena when the pool empties, paying the loot in the same transaction.
// Damage after the end, or to an ended arena, is dropped.
func Flush(ctx context.Context, db *models.DB, r lootkit.Source, arenaID uuid.UUID, damage map[string]int, grow int) (*FlushResult, error) {
	var res *FlushResult
	changed := false

	err := db.Tx(ctx, func(tx *models.DB) error {
		res = nil
		changed = false

		a, err := tx.Arenas.
			Where(ant.Eq(&models.Arenas.ID, arenaID)).
			ForUpdate().
			Single(ctx)
		if err != nil {
			return err
		}

		// A flush that lands after the end changes nothing: the deadline
		// job or the win already closed the arena.
		if a.Status != models.ArenaActive || !time.Now().Before(a.EndsAt) {
			res = &FlushResult{Status: a.Status, MaxHealth: a.MaxHealth, DamageDealt: a.DamageDealt}
			return nil
		}

		// A player without a row never dealt damage here: their inc
		// matches nothing and is skipped.
		var sum int
		for playerID, dmg := range damage {
			if dmg <= 0 {
				continue
			}
			n, err := tx.PveFights.
				Where(ant.Eq(&models.PveFights.ArenaID, &arenaID), ant.Eq(&models.PveFights.PlayerID, playerID)).
				Update(ctx, ant.Inc(&models.PveFights.BossDamage, dmg))
			if err != nil {
				return err
			}
			if n > 0 {
				sum += dmg
			}
		}

		if sum == 0 && grow == 0 {
			res = &FlushResult{Status: a.Status, MaxHealth: a.MaxHealth, DamageDealt: a.DamageDealt}
			return nil
		}

		changed = true
		a.DamageDealt += sum
		a.MaxHealth += grow * PoolPerPlayer

		won := false
		if a.DamageDealt >= a.MaxHealth {
			a.Status = models.ArenaWon
			won = true
		}

		if _, err := tx.Arenas.UpdateMany(ctx, []*models.Arena{a},
			ant.F(&models.Arenas.DamageDealt),
			ant.F(&models.Arenas.MaxHealth),
			ant.F(&models.Arenas.Status),
		); err != nil {
			return err
		}

		var shares []Share
		if won {
			if err := finishArenaFightsTx(ctx, tx, arenaID, models.PveResultWin); err != nil {
				return err
			}
			if err := payLootTx(ctx, tx, r, a); err != nil {
				return err
			}
			fights, err := tx.PveFights.
				Where(ant.Eq(&models.PveFights.ArenaID, &arenaID)).
				All(ctx)
			if err != nil {
				return err
			}
			shares = Shares(fights, a.MaxHealth)
		}

		res = &FlushResult{Status: a.Status, MaxHealth: a.MaxHealth, DamageDealt: a.DamageDealt, Shares: shares}
		return nil
	})
	if err != nil {
		return nil, err
	}

	res.Changed = changed
	return res, nil
}

// finishArenaFightsTx ends every still-active fight of an arena with a
// plain update: Activity rows carry no turn-based engine state, so there is
// nothing to replay.
func finishArenaFightsTx(ctx context.Context, tx *models.DB, arenaID uuid.UUID, result models.PveResult) error {
	res := result
	_, err := tx.PveFights.
		Where(ant.Eq(&models.PveFights.ArenaID, &arenaID), ant.Eq(&models.PveFights.Status, models.PveActive)).
		Update(ctx,
			ant.Set(&models.PveFights.Status, models.PveFinished),
			ant.Set(&models.PveFights.Result, &res),
		)
	return err
}

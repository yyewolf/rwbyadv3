package dungeons

import (
	"context"
	"time"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Save keeps a run's progress: its room, health, cleared rooms, opened
// cracked walls and taken pickups, plus LastSeenAt for the abandon job. A
// row that already ended is left alone: its payout wrote what it keeps.
func Save(ctx context.Context, db *models.DB, id uuid.UUID, room int, hp float64, cleared []int, opened []string, taken []models.DungeonPickup) error {
	_, err := db.Dungeons.
		Where(
			ant.Eq(&models.Dungeons.ID, id),
			ant.Eq(&models.Dungeons.Status, models.DungeonActive),
		).
		Update(ctx,
			ant.Set(&models.Dungeons.Room, room),
			ant.Set(&models.Dungeons.HP, hp),
			ant.Set(&models.Dungeons.Cleared, ant.JSON[[]int]{V: cleared}),
			ant.Set(&models.Dungeons.Opened, ant.JSON[[]string]{V: opened}),
			ant.Set(&models.Dungeons.Taken, ant.JSON[[]models.DungeonPickup]{V: taken}),
			ant.Set(&models.Dungeons.LastSeenAt, time.Now()),
		)
	return err
}

// Finish ends a run once, in one transaction: the row is locked for update,
// and only an active one pays. The payout comes from the taken pickups; the
// Liens and one loot box row per box go to the player, a won run's Dust
// crystals are credited to its balance, the card gets 20 XP per room
// cleared, and the row is marked with its status and end time. A row that
// already ended pays nothing: Finish returns nil, nil.
func Finish(ctx context.Context, db *models.DB, id uuid.UUID, won bool) (*Reward, error) {
	var reward *Reward
	err := db.Tx(ctx, func(tx *models.DB) error {
		run, err := tx.Dungeons.
			Where(ant.Eq(&models.Dungeons.ID, id)).
			ForUpdate().
			Single(ctx)
		if err != nil {
			return err
		}

		r, err := finishActiveTx(ctx, tx, run, won)
		if err != nil {
			return err
		}
		reward = r
		return nil
	})
	if err != nil {
		return nil, err
	}

	return reward, nil
}

// finishActiveTx pays an active run inside the caller's transaction and
// marks it ended. A run that already ended pays nothing: it returns a nil
// reward and changes nothing.
func finishActiveTx(ctx context.Context, tx *models.DB, run *models.Dungeon, won bool) (*Reward, error) {
	if run.Status != models.DungeonActive {
		return nil, nil
	}

	r := Payout(run.Taken.V, won)

	status := models.DungeonLost
	if won {
		status = models.DungeonWon
	}
	now := time.Now()
	run.Status = status
	run.EndedAt = &now
	if _, err := tx.Dungeons.UpdateMany(ctx, []*models.Dungeon{run},
		ant.F(&models.Dungeons.Status),
		ant.F(&models.Dungeons.EndedAt),
	); err != nil {
		return nil, err
	}

	if r.Liens > 0 {
		if err := ledger.Liens(ctx, tx, run.PlayerID, r.Liens, ledger.SourceDungeon, ledger.WithRef(run.ID.String())); err != nil {
			return nil, err
		}
	}

	// The crystal pays only on a won run: Payout already zeroed it
	// otherwise, and a zero delta records nothing.
	if r.Dust > 0 {
		if err := ledger.Dust(ctx, tx, run.PlayerID, r.Dust, ledger.SourceDungeon, ledger.WithRef(run.ID.String())); err != nil {
			return nil, err
		}
	}

	var boxEvents []ledger.Event
	for kind, n := range r.Boxes {
		for range n {
			if err := tx.LootBoxes.Insert(ctx, &models.LootBox{
				PlayerID: run.PlayerID,
				Type:     kind,
			}); err != nil {
				return nil, err
			}
			boxEvents = append(boxEvents, ledger.Event{
				Kind:     ledger.KindBoxGiven,
				Source:   ledger.SourceDungeon,
				PlayerID: run.PlayerID,
				Data:     map[string]any{"box": string(kind)},
			})
		}
	}
	if err := ledger.Record(ctx, tx, boxEvents...); err != nil {
		return nil, err
	}

	if err := arenas.GiveCardXPTx(ctx, tx, run.CardID, run.PlayerID, CardXPRoom*int64(len(run.Cleared.V))); err != nil {
		return nil, err
	}

	return &r, nil
}

// ActiveRun is a player's one active run, nil when they have none.
func ActiveRun(ctx context.Context, db *models.DB, playerID string) (*models.Dungeon, error) {
	run, err := db.Dungeons.
		Where(
			ant.Eq(&models.Dungeons.PlayerID, playerID),
			ant.Eq(&models.Dungeons.Status, models.DungeonActive),
		).
		Single(ctx)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	return run, nil
}

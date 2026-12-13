package arenas

import (
	"context"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pve"
)

// arenaCardXPMultiplier gives a share's card the XP of a duel win.
const arenaCardXPMultiplier = 5

// onBossDamage is the PvE engine's boss-damage hook: it adds a resolved
// turn's boss damage to the arena's shared pool under the arena row's lock,
// and ends the arena when the pool empties, paying its loot in the same
// transaction. It reports whether this hit ended the arena.
func onBossDamage(ctx context.Context, tx *models.DB, f *models.PveFight, dmg int) (bool, error) {
	if f.ArenaID == nil || dmg <= 0 {
		return false, nil
	}

	a, err := tx.Arenas.
		Where(ant.Eq(&models.Arenas.ID, *f.ArenaID)).
		ForUpdate().
		Single(ctx)
	if err != nil {
		return false, err
	}

	// A hit that lands after the arena ended no longer counts.
	if a.Status != models.ArenaActive {
		return false, nil
	}

	a.DamageDealt += dmg

	won := false
	if a.DamageDealt >= a.MaxHealth {
		a.Status = models.ArenaWon
		won = true
	}

	if _, err := tx.Arenas.UpdateMany(ctx, []*models.Arena{a},
		ant.F(&models.Arenas.DamageDealt),
		ant.F(&models.Arenas.Status),
	); err != nil {
		return false, err
	}

	if won {
		if e := pve.Current(); e != nil {
			if _, err := e.EndForArena(ctx, tx, a.ID, models.PveResultWin); err != nil {
				return false, err
			}
		}
		if err := payLootTx(ctx, tx, a); err != nil {
			return false, err
		}
	}

	ScheduleRefresh(a.ID)
	return won, nil
}

// payLootTx pays a won arena's loot, inside the transaction that ended it:
// Liens and card XP by share of damage, a classic Grimm box for the top
// contributor. Every fight of the arena counts, so a player who fled after
// dealing damage keeps their share.
func payLootTx(ctx context.Context, tx *models.DB, a *models.Arena) error {
	fights, err := tx.PveFights.
		Where(ant.Eq(&models.PveFights.ArenaID, &a.ID)).
		All(ctx)
	if err != nil {
		return err
	}

	fightByPlayer := make(map[string]*models.PveFight, len(fights))
	for _, f := range fights {
		if _, ok := fightByPlayer[f.PlayerID]; !ok {
			fightByPlayer[f.PlayerID] = f
		}
	}

	for _, s := range Shares(fights, a.MaxHealth) {
		player, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, s.PlayerID)).
			Single(ctx)
		if err != nil {
			return err
		}

		if err := tx.UpdatePlayer(ctx, s.PlayerID, ant.Inc(&models.Players.Liens, s.Liens)); err != nil {
			return err
		}

		if err := giveArenaXPTx(ctx, tx, fightByPlayer[s.PlayerID], player); err != nil {
			return err
		}

		if s.Top {
			if err := tx.LootBoxes.Insert(ctx, &models.LootBox{
				PlayerID: s.PlayerID,
				Type:     models.LootBoxClassicGrimm,
			}); err != nil {
				return err
			}
		}
	}

	return nil
}

// giveArenaXPTx grants one participant's fight card the XP of a duel win,
// inside the loot transaction. The card may be gone or sold since: a player
// who no longer owns it keeps the Liens.
func giveArenaXPTx(ctx context.Context, tx *models.DB, f *models.PveFight, player *models.Player) error {
	if f == nil {
		return nil
	}

	card, err := tx.Cards.Find(ctx, f.CardID)
	if err != nil {
		if models.IsNotFound(err) {
			return nil
		}
		return err
	}
	if card.PlayerID != player.ID {
		return nil
	}

	card.GiveXP(card.GetXPReward(arenaCardXPMultiplier, player.XPBoostActive(time.Now())))

	_, err = tx.Cards.UpdateMany(ctx, []*models.Card{card},
		ant.F(&models.Cards.ExperiencePoints),
		ant.F(&models.Cards.ExperiencePointsThreshold),
		ant.F(&models.Cards.Level),
	)
	return err
}

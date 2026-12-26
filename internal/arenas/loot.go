package arenas

import (
	"context"
	"time"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// arenaCardXPMultiplier gives a share's card the XP of a duel win.
const arenaCardXPMultiplier = 5

// MaxRewardsPerDay is how many won arenas a day pay a player, on the same
// falloff curve as duels and Grimm fights. The spawn cooldown is per server,
// so without a per player cap joining arenas across many servers paid
// without limit.
const MaxRewardsPerDay = 10

// payLootTx pays a won arena's loot, inside the transaction that ended it:
// Liens and card XP by share of damage, a classic box for the top
// contributor, each scaled by how many arenas already paid the player
// today. Every fight of the arena counts, so a player who fled after
// dealing damage keeps their share.
func payLootTx(ctx context.Context, tx *models.DB, r lootkit.Source, a *models.Arena) error {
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

		limits, err := tx.LockLimits(ctx, s.PlayerID)
		if err != nil {
			return err
		}
		percent := duels.RewardPercent(limits.ArenasRewardedToday, MaxRewardsPerDay)
		if percent == 0 {
			continue // the daily cap is reached: this arena pays them nothing
		}

		if err := ledger.Liens(ctx, tx, s.PlayerID, s.Liens*percent/100, ledger.SourceArena, ledger.WithRef(a.ID.String())); err != nil {
			return err
		}

		if err := giveArenaXPTx(ctx, tx, r, fightByPlayer[s.PlayerID], player, percent); err != nil {
			return err
		}

		if s.Top {
			if err := tx.LootBoxes.Insert(ctx, &models.LootBox{
				PlayerID: s.PlayerID,
				Type:     models.LootBoxClassic,
			}); err != nil {
				return err
			}
			if err := ledger.Record(ctx, tx, ledger.Event{
				Kind:     ledger.KindBoxGiven,
				Source:   ledger.SourceArena,
				PlayerID: s.PlayerID,
				Data:     map[string]any{"box": string(models.LootBoxClassic)},
			}); err != nil {
				return err
			}
		}

		limits.ArenasRewardedToday++
		if _, err := tx.PlayerLimits.UpdateMany(ctx, []*models.PlayerLimit{limits},
			ant.F(&models.PlayerLimits.ArenasRewardedToday),
		); err != nil {
			return err
		}
	}

	return nil
}

// giveArenaXPTx grants one participant's fight card the XP of a duel win,
// scaled by percent, inside the loot transaction. The card may be gone or
// sold since: a player who no longer owns it keeps the Liens.
func giveArenaXPTx(ctx context.Context, tx *models.DB, r lootkit.Source, f *models.PveFight, player *models.Player, percent int64) error {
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

	card.GiveXP(card.GetXPReward(r, arenaCardXPMultiplier, player.XPBoostActive(time.Now())) * percent / 100)

	return updateCardXPTx(ctx, tx, card)
}

// GiveCardXPTx grants a player's card a fixed number of XP points inside a
// transaction, by the same rule the arena pays its share XP: a card that is
// gone, or no longer the player's, keeps nothing. The dungeon runs use it
// for their per-room XP.
func GiveCardXPTx(ctx context.Context, tx *models.DB, cardID uuid.UUID, playerID string, xp int64) error {
	card, err := tx.Cards.Find(ctx, cardID)
	if err != nil {
		if models.IsNotFound(err) {
			return nil
		}
		return err
	}
	if card.PlayerID != playerID {
		return nil
	}

	card.GiveXP(xp)

	return updateCardXPTx(ctx, tx, card)
}

func updateCardXPTx(ctx context.Context, tx *models.DB, card *models.Card) error {
	_, err := tx.Cards.UpdateMany(ctx, []*models.Card{card},
		ant.F(&models.Cards.ExperiencePoints),
		ant.F(&models.Cards.ExperiencePointsThreshold),
		ant.F(&models.Cards.Level),
	)
	return err
}

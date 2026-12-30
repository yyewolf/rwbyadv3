package pve

import (
	"context"
	"fmt"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

// The reward parameters: winner card XP like a duel win, and Liens that
// scale with the Grimm's level.
const (
	grimmCardXPMultiplier = 5
	liensBase             = 30
	liensPerGrimmLevel    = 5
)

// liens is a solo win's Liens: 30 + 5 × Grimm level.
func liens(grimmLevel int64) int64 {
	return liensBase + liensPerGrimmLevel*grimmLevel
}

// levelUps carries what a granted reward changed, for the notifications sent
// after the transaction commits.
type levelUps struct {
	player      *models.Player
	card        *models.Card
	cardLevelUp bool
}

// grantRewardsTx hands a solo win's rewards to the player, inside the
// transaction that finished the fight. Arena fights get none: the arena pays
// its participants when it ends. The daily cap is checked under a row lock,
// so two fights finishing at once cannot both pass it.
func (e *Engine) grantRewardsTx(ctx context.Context, tx *models.DB, f *models.PveFight) ([]string, levelUps, error) {
	var levels levelUps

	card, err := tx.Cards.Find(ctx, f.CardID)
	if err != nil {
		return nil, levels, fmt.Errorf("pve: the player's card is gone: %w", err)
	}
	player, err := tx.Players.Where(ant.Eq(&models.Players.ID, f.PlayerID)).Single(ctx)
	if err != nil {
		return nil, levels, err
	}
	limit, err := lockLimits(ctx, tx, f.PlayerID)
	if err != nil {
		return nil, levels, err
	}

	// Rewards fall off within the day like duels'.
	percent := duels.RewardPercent(limit.GrimmRewardedToday, MaxRewardsPerDay)
	if percent == 0 {
		e.payouts.Put(f.ID, [2]duels.Payout{{Notes: []string{duels.CappedNote}}})
		return []string{"The daily reward cap is reached: no rewards."}, levels, nil
	}

	// A bought XP boost lifts the card's XP reward.
	boost := player.XPBoostActive(time.Now())
	xp := card.GetXPReward(e.deps.Rand, grimmCardXPMultiplier, boost) * percent / 100
	paid := liens(f.Fighters.V[grimmSide].Level) * percent / 100

	levels.cardLevelUp = card.GiveXP(xp)
	if _, err := tx.Cards.UpdateMany(ctx, []*models.Card{card},
		ant.F(&models.Cards.ExperiencePoints),
		ant.F(&models.Cards.ExperiencePointsThreshold),
		ant.F(&models.Cards.Level),
	); err != nil {
		return nil, levels, err
	}

	if err := ledger.Liens(ctx, tx, player.ID, paid, ledger.SourcePve, ledger.WithRef(f.ID.String())); err != nil {
		return nil, levels, err
	}

	limit.GrimmRewardedToday++
	if _, err := tx.PlayerLimits.UpdateMany(ctx, []*models.PlayerLimit{limit},
		ant.F(&models.PlayerLimits.GrimmRewardedToday),
	); err != nil {
		return nil, levels, err
	}

	levels.player = player
	levels.card = card
	e.payouts.Put(f.ID, [2]duels.Payout{{Liens: paid, CardXP: xp, Notes: duels.ReducedNotes(percent)}})

	line := fmt.Sprintf("Your card +**%d** XP and **%d** Ⱡ.", xp, paid)
	if percent < 100 {
		line = fmt.Sprintf("Your card +**%d** XP and **%d** Ⱡ (%d%%: rewards shrink after a few fights a day).", xp, paid, percent)
	}
	return []string{line}, levels, nil
}

// lockLimits loads a player's daily limits and holds its row. Players begun
// before limits existed get their row here.
func lockLimits(ctx context.Context, tx *models.DB, playerID string) (*models.PlayerLimit, error) {
	limit, err := tx.PlayerLimits.
		Where(ant.Eq(&models.PlayerLimits.PlayerID, playerID)).
		ForUpdate().
		Single(ctx)
	if err == nil {
		return limit, nil
	}
	if !models.IsNotFound(err) {
		return nil, err
	}

	// A concurrent creator may have made the row: keep theirs.
	if _, err := tx.PlayerLimits.Upsert(ctx,
		&models.PlayerLimit{PlayerID: playerID},
		ant.OnConflict(&models.PlayerLimits.PlayerID).DoNothing(),
	); err != nil {
		return nil, err
	}
	return tx.PlayerLimits.
		Where(ant.Eq(&models.PlayerLimits.PlayerID, playerID)).
		ForUpdate().
		Single(ctx)
}

// dispatchLevelUps queues the level-up notifications a granted reward
// produced. It runs after the transaction commits, so a failed interaction
// never dispatches for a change that rolled back.
func dispatchLevelUps(queue *jobs.Client, levels levelUps) {
	if levels.cardLevelUp {
		notifications.DispatchCardLevelUp(queue, levels.player, levels.card)
	}
}

// RewardsLeft is how many solo fights can still pay rewards today: the
// daily cap minus the fights already rewarded, floored at 0. A player
// without a limits row has never been rewarded, so the cap is untouched.
// No lock: a stale count only misleads a badge for a moment.
func (e *Engine) RewardsLeft(ctx context.Context, playerID string) (int, error) {
	limit, err := e.deps.DB.PlayerLimits.
		Where(ant.Eq(&models.PlayerLimits.PlayerID, playerID)).
		Single(ctx)
	if models.IsNotFound(err) {
		return MaxRewardsPerDay, nil
	}
	if err != nil {
		return 0, err
	}

	left := MaxRewardsPerDay - limit.GrimmRewardedToday
	if left < 0 {
		left = 0
	}
	return left, nil
}

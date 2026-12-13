package duels

import (
	"context"
	"fmt"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

// MaxRewardsPerDay is how often a player may receive duel rewards per day.
// Beyond it the duel is still played and recorded, without rewards, which
// limits alt-account farming without blocking play.
const MaxRewardsPerDay = 10

// The reward parameters: winner card XP like a dungeon win, loser card half
// of it, winner player XP at difficulty 1, and liens that scale with the
// winner's level.
const (
	winnerCardXPMultiplier = 5
	playerXPDifficulty     = 1
	liensBase              = 50
	liensPerWinnerLevel    = 10
)

// Rewards is what a finished duel hands out. A capped side receives nothing
// and its counter does not move.
type Rewards struct {
	WinnerCardXP   int64
	LoserCardXP    int64
	WinnerPlayerXP int64
	WinnerLiens    int64
	WinnerCapped   bool
	LoserCapped    bool
}

// Lines renders the rewards as short result lines.
func (r Rewards) Lines() []string {
	var out []string
	if r.WinnerCapped && r.LoserCapped {
		out = append(out, "The daily reward cap is reached: no rewards.")
		return out
	}
	if r.WinnerCapped {
		out = append(out, "Winner: daily reward cap reached, no rewards.")
	} else {
		out = append(out, fmt.Sprintf("Winner card +**%d** XP, winner +**%d** XP and **%d** Ⱡ.", r.WinnerCardXP, r.WinnerPlayerXP, r.WinnerLiens))
	}
	if r.LoserCapped {
		out = append(out, "Loser: daily reward cap reached, no rewards.")
	} else {
		out = append(out, fmt.Sprintf("Loser card +**%d** XP.", r.LoserCardXP))
	}
	return out
}

// levelUps carries what a granted reward changed, for the notifications sent
// after the transaction commits.
type levelUps struct {
	winnerCard   *models.Card
	loserCard    *models.Card
	winnerPlayer *models.Player
	loserPlayer  *models.Player

	winnerCardLevelUp   bool
	loserCardLevelUp    bool
	winnerPlayerLevelUp bool
	winnerLevelBefore   int64
}

// grantRewardsTx hands the rewards of a finished duel to its players, inside
// the transaction that finishes it. winnerSide is the winning fighter; a
// draw or a script error grants nothing. The daily cap is checked per player
// under a row lock, so two duels finishing at once cannot both pass it.
func grantRewardsTx(ctx context.Context, tx *models.DB, d *models.Duel, winnerSide Side) (Rewards, levelUps, error) {
	loserSide := SideOpponent
	if winnerSide == SideOpponent {
		loserSide = SideChallenger
	}

	cardOf := func(side Side) (*models.Card, error) {
		id := d.ChallengerCardID
		if side == SideOpponent {
			id = d.OpponentCardID
		}
		if id == nil {
			return nil, fmt.Errorf("duels: side %d has no card", side)
		}
		return tx.Cards.Find(ctx, *id)
	}
	playerOf := func(side Side) (*models.Player, error) {
		id := d.ChallengerID
		if side == SideOpponent {
			id = d.OpponentID
		}
		return tx.Players.Where(ant.Eq(&models.Players.ID, id)).Single(ctx)
	}

	winnerCard, err := cardOf(winnerSide)
	if err != nil {
		return Rewards{}, levelUps{}, err
	}
	loserCard, err := cardOf(loserSide)
	if err != nil {
		return Rewards{}, levelUps{}, err
	}
	winner, err := playerOf(winnerSide)
	if err != nil {
		return Rewards{}, levelUps{}, err
	}
	loser, err := playerOf(loserSide)
	if err != nil {
		return Rewards{}, levelUps{}, err
	}
	winnerLimit, err := lockLimits(ctx, tx, winner.ID)
	if err != nil {
		return Rewards{}, levelUps{}, err
	}
	loserLimit, err := lockLimits(ctx, tx, loser.ID)
	if err != nil {
		return Rewards{}, levelUps{}, err
	}

	// A bought XP boost lifts both the player's and their card's XP rewards.
	now := time.Now()
	winnerBoost := winner.XPBoostActive(now)
	loserBoost := loser.XPBoostActive(now)

	out := Rewards{
		WinnerCardXP:   winnerCard.GetXPReward(winnerCardXPMultiplier, winnerBoost),
		LoserCardXP:    winnerCard.GetXPReward(winnerCardXPMultiplier, loserBoost) / 2,
		WinnerPlayerXP: winner.GetXPReward(playerXPDifficulty, winnerBoost),
		WinnerLiens:    liensBase + liensPerWinnerLevel*winner.Level,
		WinnerCapped:   winnerLimit.DuelsRewardedToday >= MaxRewardsPerDay,
		LoserCapped:    loserLimit.DuelsRewardedToday >= MaxRewardsPerDay,
	}

	levels := levelUps{
		winnerCard:   winnerCard,
		loserCard:    loserCard,
		winnerPlayer: winner,
		loserPlayer:  loser,
	}

	grantCard := func(card *models.Card, xp int64) (bool, error) {
		if xp <= 0 {
			return false, nil
		}
		levelUp := card.GiveXP(xp)
		if _, err := tx.Cards.UpdateMany(ctx, []*models.Card{card},
			ant.F(&models.Cards.ExperiencePoints),
			ant.F(&models.Cards.ExperiencePointsThreshold),
			ant.F(&models.Cards.Level),
		); err != nil {
			return false, err
		}
		return levelUp, nil
	}

	if !out.WinnerCapped {
		levelUp, err := grantCard(winnerCard, out.WinnerCardXP)
		if err != nil {
			return Rewards{}, levelUps{}, err
		}
		levels.winnerCardLevelUp = levelUp

		levels.winnerLevelBefore = winner.Level
		winner.GiveXP(out.WinnerPlayerXP)
		winner.Liens += out.WinnerLiens
		if _, err := tx.Players.UpdateMany(ctx, []*models.Player{winner},
			ant.F(&models.Players.ExperiencePoints),
			ant.F(&models.Players.ExperiencePointsThreshold),
			ant.F(&models.Players.Level),
			ant.F(&models.Players.Liens),
		); err != nil {
			return Rewards{}, levelUps{}, err
		}
		levels.winnerPlayerLevelUp = true

		winnerLimit.DuelsRewardedToday++
	}
	if !out.LoserCapped {
		levelUp, err := grantCard(loserCard, out.LoserCardXP)
		if err != nil {
			return Rewards{}, levelUps{}, err
		}
		levels.loserCardLevelUp = levelUp

		loserLimit.DuelsRewardedToday++
	}

	if _, err := tx.PlayerLimits.UpdateMany(ctx, []*models.PlayerLimit{winnerLimit, loserLimit},
		ant.F(&models.PlayerLimits.DuelsRewardedToday),
	); err != nil {
		return Rewards{}, levelUps{}, err
	}

	return out, levels, nil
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
func dispatchLevelUps(deps *deps.Deps, levels levelUps) {
	if levels.winnerCardLevelUp {
		notifications.DispatchCardLevelUp(deps, levels.winnerPlayer, levels.winnerCard)
	}
	if levels.loserCardLevelUp {
		notifications.DispatchCardLevelUp(deps, levels.loserPlayer, levels.loserCard)
	}
	if levels.winnerPlayerLevelUp {
		notifications.DispatchPlayerLevelUp(deps, levels.winnerPlayer, levels.winnerLevelBefore)
	}
}

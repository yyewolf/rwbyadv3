package duels

import (
	"context"
	"fmt"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

// MaxRewardsPerDay is how often a player may receive duel rewards per day.
// Beyond it the duel is still played and recorded, without rewards, which
// limits alt-account farming without blocking play.
const MaxRewardsPerDay = 10

// Rewards fall off within the day, so spamming fights pays less and less:
// the first fullRewardFights rewarded fights pay in full, the next ones pay
// halfRewardPercent until halfRewardFights, then quarterRewardPercent until
// the daily cap. Grimm fights use the same curve.
const (
	fullRewardFights     = 3
	halfRewardFights     = 6
	halfRewardPercent    = 50
	quarterRewardPercent = 25
)

// RewardPercent is the share of a fight's rewards a player gets, given how
// many fights of that kind already paid them today. It is 0 at the cap.
func RewardPercent(rewardedToday, limit int) int64 {
	switch {
	case rewardedToday >= limit:
		return 0
	case rewardedToday < fullRewardFights:
		return 100
	case rewardedToday < halfRewardFights:
		return halfRewardPercent
	default:
		return quarterRewardPercent
	}
}

// scale applies a reward percentage, rounding down.
func scale(amount, percent int64) int64 {
	return amount * percent / 100
}

// The reward parameters: winner card XP like a dungeon win, loser card half
// of it, winner player XP at difficulty 1, and liens that scale with the
// winner's level.
const (
	winnerCardXPMultiplier = 5
	playerXPDifficulty     = 1
	liensBase              = 50
	liensPerWinnerLevel    = 10
)

// loserCardXP is the losing card's XP: half of the winner card's roll, so
// losing to a stronger card still pays more, but never more than the losing
// card would roll for a win of its own. Without the cap a low level card
// losing to a much higher one would gain many levels from one lost fight.
// Half of its own roll is the floor, so losing to a level 500 card, whose
// roll is 0, still pays something.
func loserCardXP(winnerRoll, ownWinRoll int64) int64 {
	return min(max(winnerRoll, ownWinRoll)/2, ownWinRoll)
}

// minTurnsForQuitRewards is how many turns a duel must have resolved before
// a forfeit or two missed turns pay the winner. Before it nobody is paid,
// so two accounts cannot farm the daily rewards by challenging and giving
// up at once.
const minTurnsForQuitRewards = 3

// Rewards is what a finished duel hands out, already scaled by each side's
// reward percentage. A capped side receives nothing and its counter does not
// move.
type Rewards struct {
	WinnerCardXP   int64
	LoserCardXP    int64
	WinnerPlayerXP int64
	WinnerLiens    int64
	WinnerCapped   bool
	LoserCapped    bool
	// WinnerPercent and LoserPercent are the shares paid, 100 for a full
	// reward. Zero means 100 (a Rewards built without them).
	WinnerPercent int64
	LoserPercent  int64
	// LoserQuit is a loser who forfeited or missed their turns: they get
	// nothing and their daily counter does not move.
	LoserQuit bool
}

// reduced renders a reduced share as a short note, empty for a full one.
func reduced(percent int64) string {
	if percent == 0 || percent >= 100 {
		return ""
	}
	return fmt.Sprintf(" (%d%%: rewards shrink after a few fights a day)", percent)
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
		out = append(out, fmt.Sprintf("Winner card +**%d** XP, winner +**%d** XP and **%d** Ⱡ%s.", r.WinnerCardXP, r.WinnerPlayerXP, r.WinnerLiens, reduced(r.WinnerPercent)))
	}
	switch {
	case r.LoserQuit:
		out = append(out, "Loser: no rewards for giving up.")
	case r.LoserCapped:
		out = append(out, "Loser: daily reward cap reached, no rewards.")
	default:
		out = append(out, fmt.Sprintf("Loser card +**%d** XP%s.", r.LoserCardXP, reduced(r.LoserPercent)))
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
// draw or a script error grants nothing. loserQuit leaves the loser unpaid,
// for a forfeit or missed turns. The daily cap is checked per player under a
// row lock, so two duels finishing at once cannot both pass it.
func grantRewardsTx(ctx context.Context, tx *models.DB, r lootkit.Source, d *models.Duel, winnerSide Side, loserQuit bool) (Rewards, levelUps, error) {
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

	winnerPercent := RewardPercent(winnerLimit.DuelsRewardedToday, MaxRewardsPerDay)
	loserPercent := RewardPercent(loserLimit.DuelsRewardedToday, MaxRewardsPerDay)
	out := Rewards{
		WinnerCardXP: scale(winnerCard.GetXPReward(r, winnerCardXPMultiplier, winnerBoost), winnerPercent),
		LoserCardXP: scale(loserCardXP(
			winnerCard.GetXPReward(r, winnerCardXPMultiplier, loserBoost),
			loserCard.GetXPReward(r, winnerCardXPMultiplier, loserBoost),
		), loserPercent),
		WinnerPlayerXP: scale(winner.GetXPReward(r, playerXPDifficulty, winnerBoost), winnerPercent),
		WinnerLiens:    scale(liensBase+liensPerWinnerLevel*winner.Level, winnerPercent),
		WinnerCapped:   winnerPercent == 0,
		LoserCapped:    loserPercent == 0,
		WinnerPercent:  winnerPercent,
		LoserPercent:   loserPercent,
	}
	if loserQuit {
		out.LoserCardXP, out.LoserCapped, out.LoserQuit = 0, false, true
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
		levels.winnerPlayerLevelUp = winner.GiveXP(out.WinnerPlayerXP)
		if _, err := tx.Players.UpdateMany(ctx, []*models.Player{winner},
			ant.F(&models.Players.ExperiencePoints),
			ant.F(&models.Players.ExperiencePointsThreshold),
			ant.F(&models.Players.Level),
		); err != nil {
			return Rewards{}, levelUps{}, err
		}
		// The liens go through the ledger; the in-memory balance is kept up
		// to date for the notifications sent after the commit.
		if err := ledger.Liens(ctx, tx, winner.ID, out.WinnerLiens, ledger.SourceDuel, ledger.WithRef(d.ID.String())); err != nil {
			return Rewards{}, levelUps{}, err
		}
		winner.Liens += out.WinnerLiens

		winnerLimit.DuelsRewardedToday++
	}
	if !out.LoserCapped && !out.LoserQuit {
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
func dispatchLevelUps(queue *jobs.Client, levels levelUps) {
	if levels.winnerCardLevelUp {
		notifications.DispatchCardLevelUp(queue, levels.winnerPlayer, levels.winnerCard)
	}
	if levels.loserCardLevelUp {
		notifications.DispatchCardLevelUp(queue, levels.loserPlayer, levels.loserCard)
	}
	if levels.winnerPlayerLevelUp {
		notifications.DispatchPlayerLevelUp(queue, levels.winnerPlayer, levels.winnerLevelBefore)
	}
}

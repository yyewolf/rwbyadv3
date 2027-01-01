// Package votes pays the reward for voting for the bot on Top.GG. The
// top.gg webhook calls Vote, which pays on arrival; /daily shows what the
// last vote paid and pays votes left waiting from before votes paid on
// arrival (ClaimPending).
package votes

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Cooldown is how often top.gg takes a vote from one user.
const Cooldown = 12 * time.Hour

// StreakWindow is how long after a vote the next one keeps the streak.
const StreakWindow = 24 * time.Hour

// minGap is the shortest time between two votes the bot counts: a vote
// closer to the last one is a retried or replayed delivery. The margin under
// Cooldown absorbs clock skew.
const minGap = 11 * time.Hour

// ErrRepeated says the vote was already counted: a retried or replayed
// delivery, which pays nothing and leaves the streak alone.
var ErrRepeated = errors.New("votes: vote already counted")

// ErrNothingPending says the player has no vote waiting for /daily.
var ErrNothingPending = errors.New("votes: no vote waiting")

// Paid is what a vote paid and the streak day it paid for.
type Paid struct {
	Streak int64
	At     time.Time
	models.VoteReward
}

// Vote counts a vote made at now and pays it, all in one transaction. A
// vote less than minGap after the last one returns ErrRepeated.
func Vote(ctx context.Context, db *models.DB, r lootkit.Source, playerID string, now time.Time) (Paid, error) {
	daily, err := db.GetOrCreateDaily(ctx, playerID)
	if err != nil {
		return Paid{}, err
	}

	paid := Paid{Streak: nextStreak(daily.Streak, daily.LastVoteAt, now), At: now}
	paid.VoteReward = roll(r, paid.Streak)

	err = db.Tx(ctx, func(tx *models.DB) error {
		// The condition makes a repeated delivery a no-op: of two racing
		// on one vote, only the first moves LastVoteAt and pays.
		n, err := tx.Dailies.
			Where(
				ant.Eq(&models.Dailies.ID, daily.ID),
				ant.Lt(&models.Dailies.LastVoteAt, now.Add(-minGap)),
			).
			Update(ctx,
				ant.Set(&models.Dailies.LastVoteAt, now),
				ant.Set(&models.Dailies.Streak, paid.Streak),
				ant.Set(&models.Dailies.LastVoteReward, ant.JSON[*models.VoteReward]{V: &paid.VoteReward}),
			)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrRepeated
		}
		return pay(ctx, tx, playerID, paid)
	})
	return paid, err
}

// ClaimPending pays a vote left waiting by the bot before votes paid on
// arrival, and stores it as the last vote's reward. It returns
// ErrNothingPending when there is none.
//
// TODO(votes): remove (issue 216) once the release that pays votes on arrival has been
// in prod past the vote cooldown, with Daily.HasVoted and its column.
func ClaimPending(ctx context.Context, db *models.DB, r lootkit.Source, playerID string) (Paid, error) {
	daily, err := db.GetOrCreateDaily(ctx, playerID)
	if err != nil {
		return Paid{}, err
	}
	if !daily.HasVoted {
		return Paid{}, ErrNothingPending
	}

	paid := Paid{Streak: daily.Streak, At: daily.LastVoteAt}
	paid.VoteReward = roll(r, paid.Streak)

	err = db.Tx(ctx, func(tx *models.DB) error {
		// Of two /daily racing on one vote, only the one that flips it pays.
		n, err := tx.Dailies.
			Where(ant.Eq(&models.Dailies.ID, daily.ID), ant.Eq(&models.Dailies.HasVoted, true)).
			Update(ctx,
				ant.Set(&models.Dailies.HasVoted, false),
				ant.Set(&models.Dailies.LastVoteReward, ant.JSON[*models.VoteReward]{V: &paid.VoteReward}),
			)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNothingPending
		}
		return pay(ctx, tx, playerID, paid)
	})
	return paid, err
}

// pay writes a vote's ledger rows and credits its reward.
func pay(ctx context.Context, tx *models.DB, playerID string, paid Paid) error {
	// The claim is recorded first: the loot below names its own sources,
	// and this row says the vote paid, with the day of the streak.
	if err := ledger.Record(ctx, tx, ledger.Event{
		Kind:     ledger.KindDailyClaimed,
		Source:   ledger.SourceDaily,
		PlayerID: playerID,
		Data:     map[string]any{"streak": paid.Streak},
	}); err != nil {
		return err
	}
	if paid.Liens > 0 {
		return ledger.Liens(ctx, tx, playerID, paid.Liens, ledger.SourceDaily)
	}
	return nil
}

// Last is what the player's last vote paid; false when no vote has paid
// since rewards were stored.
func Last(daily *models.Daily) (Paid, bool) {
	if daily == nil || daily.LastVoteReward.V == nil {
		return Paid{}, false
	}
	return Paid{Streak: daily.Streak, At: daily.LastVoteAt, VoteReward: *daily.LastVoteReward.V}, true
}

// RewardLines describes what a vote paid, one line per gift.
func RewardLines(r models.VoteReward) []string {
	var lines []string
	if r.Liens > 0 {
		lines = append(lines, fmt.Sprintf("You found **%d Ⱡ** (Liens)!", r.Liens))
	}
	if len(lines) == 0 {
		lines = append(lines, "Nothing this time, better luck on your next vote.")
	}
	return lines
}

// nextStreak is a vote's new streak: one more than the last, or a fresh
// start when the last vote is more than StreakWindow old.
func nextStreak(streak int64, lastVote, now time.Time) int64 {
	if now.Sub(lastVote) > StreakWindow {
		streak = 0
	}
	return streak + 1
}

// liensChance is how often a vote pays Liens. It is the 89% the old five
// draw table paid, rounded.
const liensChance = 0.89

// table is one vote's loot: a chance of Liens centred on 120 Ⱡ per day of
// the weekly streak, held between 100 and 1500.
func table(streak int64) lootkit.Entry[string] {
	mean := float64(120 * (streak%7 + 1))
	return lootkit.Chance(liensChance, lootkit.Amount("liens", lootkit.Clamp(lootkit.Normal(mean, 50), 100, 1500)))
}

// roll draws one vote's reward from r.
func roll(r lootkit.Source, streak int64) models.VoteReward {
	return models.VoteReward{Liens: int64(lootkit.Count(lootkit.Roll(r, table(streak)), "liens"))}
}

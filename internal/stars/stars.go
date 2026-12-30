// Package stars pays the one time reward for starring the game's GitHub
// repository. The web callback verifies the star with GitHub and calls
// Claim; /star pays stars verified before the reward existed. Each player
// is paid once, and each GitHub account pays one player.
package stars

import (
	"context"
	"errors"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Reward is the box a verified star pays.
const Reward = models.LootBoxRare

// MinAccountAge is how old a GitHub account must be to verify a star.
// The unique account rule already stops one GitHub account paying several
// players; this keeps fresh throwaway accounts from doing the same.
const MinAccountAge = 30 * 24 * time.Hour

// LinkLifetime is how long a /star verify link works.
const LinkLifetime = time.Hour

// PaidMessage tells a player their star was rewarded. open is the /open
// command mention, empty when the bot does not know it.
func PaidMessage(open string) string {
	if open == "" {
		open = "`/open`"
	}
	return "Thank you for starring the repository! A **Rare box** was added to your boxes: open it with " + open + "."
}

var (
	// ErrAlreadyClaimed says the player was already paid for a star.
	ErrAlreadyClaimed = errors.New("stars: reward already claimed")
	// ErrAccountUsed says the GitHub account already paid another player.
	ErrAccountUsed = errors.New("stars: github account already used by another player")
	// ErrAccountTooNew says the GitHub account is younger than MinAccountAge.
	ErrAccountTooNew = errors.New("stars: github account too new")
)

// CheckAccount refuses a GitHub account created less than MinAccountAge
// before now. A zero creation date (GitHub did not say) is refused too.
func CheckAccount(created, now time.Time) error {
	if created.IsZero() || now.Sub(created) < MinAccountAge {
		return ErrAccountTooNew
	}
	return nil
}

// Pending reports a star verified before the reward existed and never paid:
// the GitHub account it was verified with, and whether there is one.
func Pending(star *models.GithubStar) (githubUserID string, ok bool) {
	if star == nil || !star.HasStarred || star.RewardedAt != nil || star.GithubUserID == nil {
		return "", false
	}
	return *star.GithubUserID, true
}

// Claim records githubUserID's verified star for playerID and gives the
// Reward box, in one transaction. The conditional update on RewardedAt
// makes two racing claims for one player pay once (ErrAlreadyClaimed), and
// the unique GithubUserID makes two players racing on one GitHub account
// pay once (ErrAccountUsed). The caller has verified the star itself.
func Claim(ctx context.Context, db *models.DB, playerID, githubUserID string, now time.Time) error {
	return db.Tx(ctx, func(tx *models.DB) error {
		// Players are given a row at /begin, but older ones may lack it.
		if _, err := tx.GithubStars.Upsert(ctx, &models.GithubStar{PlayerID: playerID},
			ant.OnConflict(&models.GithubStars.PlayerID).DoNothing()); err != nil {
			return err
		}

		n, err := tx.GithubStars.
			Where(ant.Eq(&models.GithubStars.PlayerID, playerID), ant.IsNull(&models.GithubStars.RewardedAt)).
			Update(ctx,
				ant.Set(&models.GithubStars.GithubUserID, &githubUserID),
				ant.Set(&models.GithubStars.HasStarred, true),
				ant.Set(&models.GithubStars.RewardedAt, &now),
			)
		if ant.IsUniqueViolation(err) {
			return ErrAccountUsed
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrAlreadyClaimed
		}

		if err := tx.LootBoxes.Insert(ctx, &models.LootBox{PlayerID: playerID, Type: Reward}); err != nil {
			return err
		}
		return ledger.Record(ctx, tx, ledger.Event{
			Kind:     ledger.KindBoxGiven,
			Source:   ledger.SourceStar,
			PlayerID: playerID,
			Data:     map[string]any{"box": string(Reward)},
		})
	})
}

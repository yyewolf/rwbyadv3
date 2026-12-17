package badges

import (
	"context"
	"fmt"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Earned is a badge a player holds, and when it was earned.
type Earned struct {
	Badge
	EarnedAt time.Time
}

// Award records a badge for a player and reports whether it was newly
// earned. The row's primary key keeps awarding twice harmless: an existing
// badge keeps the earned date of its first award, and only a new one is
// recorded as badge.granted, with src naming where the badge came from. A
// badge the registry does not know is a programming error.
func Award(ctx context.Context, tx *models.DB, src ledger.Source, playerID, badgeID string, now time.Time) (bool, error) {
	if _, ok := Get(badgeID); !ok {
		return false, fmt.Errorf("badges: unknown badge id %q", badgeID)
	}

	newly, err := tx.PlayerBadges.Upsert(ctx, &models.PlayerBadge{
		PlayerID: playerID,
		BadgeID:  badgeID,
		EarnedAt: now,
	}, ant.OnConflict(&models.PlayerBadges.PlayerID).And(ant.F(&models.PlayerBadges.BadgeID)).DoNothing())
	if err != nil {
		return false, err
	}
	if !newly {
		return false, nil
	}

	return true, ledger.Record(ctx, tx, ledger.Event{
		Kind:     ledger.KindBadgeGranted,
		Source:   src,
		PlayerID: playerID,
		Data:     map[string]any{"badge": badgeID},
	})
}

// ForPlayer lists the badges a player holds, in registry order. A stored
// badge_id the registry no longer knows is skipped, not an error.
func ForPlayer(ctx context.Context, db *models.DB, playerID string) ([]Earned, error) {
	rows, err := db.PlayerBadges.
		Where(ant.Eq(&models.PlayerBadges.PlayerID, playerID)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	at := make(map[string]time.Time, len(rows))
	for _, row := range rows {
		at[row.BadgeID] = row.EarnedAt
	}

	var out []Earned
	for _, badge := range All() {
		if when, ok := at[badge.ID]; ok {
			out = append(out, Earned{Badge: badge, EarnedAt: when})
		}
	}

	return out, nil
}

// CountEarnedKind counts the earned badges in a player's list, against the
// registry's total of earned badges. Granted badges show but never count
// toward the total, since they cannot be worked towards.
func CountEarnedKind(list []Earned) (earned, total int) {
	for _, e := range list {
		if e.Kind == KindEarned {
			earned++
		}
	}

	for _, badge := range All() {
		if badge.Kind == KindEarned {
			total++
		}
	}

	return earned, total
}

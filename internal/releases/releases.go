// Package releases keeps the cards released at run time, from the
// card_releases table, in every process: the bot, web and game modules may
// run apart, and each one rolls or shows boxes.
package releases

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Every is how often a process reads the releases again. Whatever depends on
// every process knowing a release waits Settled after it.
const (
	Every   = 30 * time.Second
	Settled = 2 * time.Minute
)

// Load reads the releases into the card library.
func Load(ctx context.Context, db *models.DB) error {
	rows, err := db.CardReleases.All(ctx)
	if err != nil {
		return err
	}
	at := make(map[string]time.Time, len(rows))
	for _, r := range rows {
		at[r.CardID] = r.ReleasedAt
	}
	cards.SetReleases(at)
	return nil
}

// Watch loads the releases until ctx ends. A failed read keeps the last ones.
func Watch(ctx context.Context, db *models.DB) {
	tick := time.NewTicker(Every)
	defer tick.Stop()
	for {
		if err := Load(ctx, db); err != nil && ctx.Err() == nil {
			slog.Error("could not load the released cards", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Members are the base cards of a set.
func Members(cs map[string]*cards.Card, set string) []*cards.Card {
	var out []*cards.Card
	for _, c := range cs {
		if c.Parent == nil && slices.Contains(c.Categories, set) {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b *cards.Card) int {
		if a.ID < b.ID {
			return -1
		}
		return 1
	})
	return out
}

// Held are the sets of at least two characters with nothing in the boxes
// yet, sorted by name.
func Held(cs map[string]*cards.Card) []string {
	count := map[string]int{}
	out := map[string]bool{}
	for _, c := range cs {
		if c.Parent != nil {
			continue
		}
		for _, set := range c.Categories {
			count[set]++
			out[set] = out[set] || c.IsLootable()
		}
	}
	held := []string{}
	for set, n := range count {
		// "/" is what the card files write for no set.
		if n >= 2 && !out[set] && set != "/" {
			held = append(held, set)
		}
	}
	slices.Sort(held)
	return held
}

// Release puts a set's characters in the boxes. Other processes follow
// within Every; the caller's follows its next Load.
func Release(ctx context.Context, tx *models.DB, cs map[string]*cards.Card, set string, now time.Time) error {
	for _, c := range Members(cs, set) {
		if _, err := tx.CardReleases.Upsert(ctx,
			&models.CardRelease{CardID: c.ID, ReleasedAt: now},
			ant.OnConflict(&models.CardReleases.CardID).DoNothing(),
		); err != nil {
			return err
		}
	}
	return nil
}

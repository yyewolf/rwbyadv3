package badges

import (
	"context"
	"log/slog"
	"sort"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// familiesOf groups the library by family — a base card and its variants —
// and lists, per family, the sets any of its members carries. A family
// whose only member with a set is a seasonal variant still counts once,
// through its base card.
func familiesOf(cs map[string]*cards.Card) map[string]map[string]bool {
	families := make(map[string]map[string]bool)
	for _, c := range cs {
		base := c.Base().ID
		if families[base] == nil {
			families[base] = make(map[string]bool)
		}
		for _, s := range c.Categories {
			families[base][s] = true
		}
	}

	return families
}

// setFamilies lists, sorted, the base card ids whose family carries the set.
func setFamilies(cs map[string]*cards.Card, set string) []string {
	families := familiesOf(cs)

	var ids []string
	for base, sets := range families {
		if sets[set] {
			ids = append(ids, base)
		}
	}
	sort.Strings(ids)

	return ids
}

// CompletedSets returns, sorted, every set of the card library the player's
// cards fully cover. owned holds card type ids. A set is complete when the
// player owns a card of every family that carries it — any variant covers
// its base's family — and ids the library does not know are ignored. Sets
// the registry has no badge for come back too; CheckCollections filters
// them out.
func CompletedSets(owned []string, cs map[string]*cards.Card) []string {
	families := familiesOf(cs)

	have := make(map[string]bool, len(owned))
	for _, id := range owned {
		if c := cs[id]; c != nil {
			have[c.Base().ID] = true
		}
	}

	// A set no family carries (an empty library entry) is never complete.
	var out []string
	for set := range requiredSets(families) {
		complete := true
		for base, sets := range families {
			if sets[set] && !have[base] {
				complete = false
				break
			}
		}
		if complete {
			out = append(out, set)
		}
	}
	sort.Strings(out)

	return out
}

// requiredSets lists the sets at least one family carries.
func requiredSets(families map[string]map[string]bool) map[string]bool {
	out := make(map[string]bool)
	for _, sets := range families {
		for s := range sets {
			out[s] = true
		}
	}

	return out
}

// CheckCollections awards every collection badge the player's cards now
// complete, in one transaction with the path that gave them a card. The
// new grants are recorded with src naming where the cards came from. It
// returns the newly earned badges only: a badge the player already holds
// stays as it was. The caller is responsible for the badge awards it can
// show; an error here should not fail the action that gained the card.
func CheckCollections(ctx context.Context, tx *models.DB, src ledger.Source, playerID string, cs map[string]*cards.Card, now time.Time) ([]Badge, error) {
	rows, err := tx.Cards.
		Where(ant.Eq(&models.Cards.PlayerID, playerID)).
		Column(&models.Cards.CardType).
		All(ctx)
	if err != nil {
		return nil, err
	}

	owned := make([]string, 0, len(rows))
	for _, row := range rows {
		owned = append(owned, row.CardType)
	}

	var earned []Badge
	for _, set := range CompletedSets(owned, cs) {
		badge, ok := badgeForSet(set)
		if !ok {
			continue
		}

		isNew, err := Award(ctx, tx, src, playerID, badge.ID, now)
		if err != nil {
			return nil, err
		}
		if isNew {
			earned = append(earned, badge)
		}
	}

	return earned, nil
}

// Collect is what the card-gaining paths call: it runs CheckCollections
// inside a savepoint of the transaction tx — a transaction of its own
// when tx is not one — and never fails. The new grants are recorded with
// src naming where the cards came from. An error is logged and the check
// rolls back, leaving the badges for the next ownership change; the
// action that gained the card succeeds either way. It returns the newly
// earned badges, empty when the check failed.
func Collect(ctx context.Context, tx *models.DB, src ledger.Source, playerID string, cs map[string]*cards.Card, now time.Time) []Badge {
	var earned []Badge
	if err := tx.Tx(ctx, func(btx *models.DB) error {
		var err error
		earned, err = CheckCollections(ctx, btx, src, playerID, cs, now)
		return err
	}); err != nil {
		slog.Error("badges: collection check failed", "err", err)
		return nil
	}

	return earned
}

package market

import (
	"log/slog"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/market"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestMarketSearchQueries runs the market searches against a real, freshly
// migrated Postgres, given by TEST_DATABASE_URL. It guards the SQL
// itself: a nested relation condition once rendered an invalid reference.
func TestMarketSearchQueries(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	pool, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if err := models.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	h := &MarketApiHandler{market: market.New(&deps.Deps{DB: db})}

	// One listing of a Ruby card by "weissfan". Fixed ids, so a rerun on the
	// same database finds it already there.
	_, err = pool.Exec(t.Context(), `
		INSERT INTO players (id, created_at, updated_at, username, liens, liens_in_auction, level,
			experience_points, experience_points_threshold, backpack_level, backpack_reserved_slots, dust,
			first_steps_hidden)
		VALUES ('1', now(), now(), 'weissfan', 0, 0, 1, 0, 10, 1, 0, 0, false) ON CONFLICT DO NOTHING;
		INSERT INTO card_types (id, name, s_categories)
		VALUES ('ruby', 'Ruby Rose', 'team rwby;huntress')
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, s_categories = EXCLUDED.s_categories;
		INSERT INTO cards (id, created_at, updated_at, player_id, card_type, position, available, level,
			experience_points, experience_points_threshold, rarity, buffs, individual_value, effort_value, metadata, owned_at)
		VALUES ('00000000-0000-0000-0000-000000000001', now(), now(), '1', 'ruby', 0, false, 1, 0, 10, 0, 0,
			50, 0, '{}', now()) ON CONFLICT DO NOTHING;
		INSERT INTO listings (id, created_at, updated_at, player_id, card_id, price, note)
		VALUES ('00000000-0000-0000-0000-000000000002', now(), now(), '1',
			'00000000-0000-0000-0000-000000000001', 100, '') ON CONFLICT DO NOTHING;`)
	if err != nil {
		t.Fatal(err)
	}

	// The database is shared with the other packages' tests, so the
	// unfiltered page is only checked for running at all.
	if _, err := h.GetListings(t.Context(), &SearchInput{}); err != nil {
		t.Errorf("listings, unfiltered: %v", err)
	}
	if _, err := h.GetAuctions(t.Context(), &SearchInput{}); err != nil {
		t.Errorf("auctions, unfiltered: %v", err)
	}

	for query, want := range map[string]int64{
		"ROSE":            1, // card name, any case
		"huntress":        1, // card category
		"weiss":           1, // seller
		"blakebelladonna": 0,
	} {
		out, err := h.GetListings(t.Context(), &SearchInput{Query: query})
		if err != nil {
			t.Errorf("listings %q: %v", query, err)
			continue
		}
		if got := out.Body.Pagination.TotalItems; got != want {
			t.Errorf("listings %q: %d found, want %d", query, got, want)
		}
		if _, err := h.GetAuctions(t.Context(), &SearchInput{Query: query}); err != nil {
			t.Errorf("auctions %q: %v", query, err)
		}
	}
}

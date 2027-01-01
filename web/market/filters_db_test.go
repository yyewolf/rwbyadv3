package market

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/market"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestAuctionFilters narrows and sorts auctions over HTTP, so the query
// parameters are covered along with the SQL.
func TestAuctionFilters(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := models.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	h := &MarketApiHandler{market: market.New(market.Deps{DB: db})}
	_, api := humatest.New(t, huma.DefaultConfig("test", "1"))
	huma.Get(api, "/auctions", h.GetAuctions)

	// Same seed as the other packages' tests, which share the database.
	if _, err := db.CardTypes.Upsert(ctx,
		&models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"},
		ant.OnConflict(&models.CardTypes.ID),
	); err != nil {
		t.Fatal(err)
	}

	// The seller's name is unique to this run: searching it leaves the other
	// tests' auctions out.
	id := snowflake.New(time.Now()).String()
	seller := "seller-" + id
	if err := db.Players.Insert(ctx, models.NewPlayer(id, seller)); err != nil {
		t.Fatal(err)
	}

	names := map[string]string{}
	now := time.Now()
	for _, a := range []struct {
		name string
		age  time.Duration
		ends time.Duration
		bids []int64
	}{
		{"none", 4 * time.Hour, 3 * time.Hour, nil},
		{"cheap", 3 * time.Hour, 1 * time.Hour, []int64{50, 100, 150}},
		{"mid", 2 * time.Hour, 4 * time.Hour, []int64{500}},
		{"dear", 1 * time.Hour, 2 * time.Hour, []int64{200, 900}},
	} {
		card := &models.Card{
			PlayerID: id,
			CardType: "ruby",
			Level:    1,
			Metadata: models.CardMetadata{Location: "auction"},
			OwnedAt:  now,
		}
		if err := db.Cards.Insert(ctx, card); err != nil {
			t.Fatal(err)
		}
		auction := &models.Auction{PlayerID: id, CardID: card.ID, EndsAt: now.Add(a.ends)}
		if err := db.Auctions.Insert(ctx, auction); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, "UPDATE auctions SET created_at = $1 WHERE id = $2", now.Add(-a.age), auction.ID.String()); err != nil {
			t.Fatal(err)
		}
		for _, price := range a.bids {
			if err := db.AuctionBids.Insert(ctx, &models.AuctionBid{AuctionID: auction.ID, PlayerID: id, Price: price}); err != nil {
				t.Fatal(err)
			}
		}
		names[auction.ID.String()] = a.name
	}

	for _, tt := range []struct {
		params string
		want   []string
	}{
		{"", []string{"dear", "mid", "cheap", "none"}},
		{"sort=newest", []string{"dear", "mid", "cheap", "none"}},
		{"sort=ending_soon", []string{"cheap", "dear", "none", "mid"}},
		{"sort=price_low", []string{"none", "cheap", "mid", "dear"}},
		{"sort=price_high", []string{"dear", "mid", "cheap", "none"}},
		{"sort=bids", []string{"cheap", "dear", "mid", "none"}},
		// The price is the best bid: 200 on dear and 50 on cheap do not count.
		{"min_price=150&sort=price_low", []string{"cheap", "mid", "dear"}},
		{"max_price=500&sort=price_low", []string{"none", "cheap", "mid"}},
		{"min_price=151&max_price=899", []string{"mid"}},
		{"min_price=901", nil},
	} {
		t.Run(tt.params, func(t *testing.T) {
			resp := api.Get("/auctions?query=" + url.QueryEscape(seller) + "&" + tt.params)
			if resp.Code != http.StatusOK {
				t.Fatalf("status %d: %s", resp.Code, resp.Body)
			}
			var body struct {
				Data []struct {
					ID string `json:"id"`
				} `json:"data"`
				Pagination struct {
					Total int `json:"total_items"`
				} `json:"pagination"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}

			var got []string
			for _, a := range body.Data {
				got = append(got, names[a.ID])
			}
			if !slices.Equal(got, tt.want) || body.Pagination.Total != len(tt.want) {
				t.Errorf("got %v of %d, want %v", got, body.Pagination.Total, tt.want)
			}
		})
	}

	if resp := api.Get("/auctions?sort=cheapest"); resp.Code != http.StatusUnprocessableEntity {
		t.Errorf("an unknown sort answered %d, want 422", resp.Code)
	}
}

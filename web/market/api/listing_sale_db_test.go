package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/session"
)

// stubRest answers the one rest call the purchase's DM footer makes, so the
// test never needs a live Discord client. Everything else panics: it must
// not be called.
type stubRest struct{ rest.Rest }

func (stubRest) GetCurrentUser(string, ...rest.RequestOpt) (*discord.OAuth2User, error) {
	return &discord.OAuth2User{User: discord.User{ID: 1, Username: "test-bot", Discriminator: "0"}}, nil
}

// TestListingSaleRecords runs a market purchase against TEST_DATABASE_URL:
// the sale records one card.moved for the buyer and one listing.sold row
// per side, each carrying the listing's price.
func TestListingSaleRecords(t *testing.T) {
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
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	jc, workers, err := jobs.New(pool)
	if err != nil {
		t.Fatal(err)
	}

	cfg := &env.Config{}
	cfg.App.BackpackSize = 20
	d := &deps.Deps{
		DB: db, Jobs: jc, Workers: workers, Events: events.New(), Config: cfg,
		Client: &bot.Client{Rest: stubRest{}},
	}

	// The card library stands in for the real one: the purchase's DM names
	// the card through it.
	old := cards.Cards
	cards.Cards = map[string]*cards.Card{"ruby": {ID: "ruby", Name: "Ruby Rose"}}
	t.Cleanup(func() { cards.Cards = old })

	seller := models.NewPlayer("sale-seller", "sale-seller")
	if err := db.Players.Insert(ctx, seller); err != nil {
		t.Fatal(err)
	}
	buyer := models.NewPlayer("sale-buyer", "sale-buyer")
	buyer.Liens = 500
	if err := db.Players.Insert(ctx, buyer); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, id := range []string{seller.ID, buyer.ID} {
			_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, id)).Delete(bg)
			_, _ = db.Listings.Where(ant.Eq(&models.Listings.PlayerID, id)).Delete(bg)
			_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, id)).Delete(bg)
			_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(bg)
		}
	})

	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	card := &models.Card{
		PlayerID: seller.ID, CardType: "ruby", Available: false, Level: 1,
		Metadata: models.CardMetadata{Location: "listings"}, OwnedAt: time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	listing := &models.Listing{PlayerID: seller.ID, CardID: card.ID, Price: 100}
	if err := db.Listings.Insert(ctx, listing); err != nil {
		t.Fatal(err)
	}

	h := &MarketApiHandler{deps: d}
	sess := &models.Cookie{PlayerID: buyer.ID, Player: buyer}
	if _, err := h.PurchaseListing(session.WithSession(ctx, sess), &PurchaseListingInput{ListingID: listing.ID.String()}); err != nil {
		t.Fatalf("PurchaseListing: %v", err)
	}

	buyerEvents, err := db.Events.Where(ant.Eq(&models.Events.PlayerID, buyer.ID)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sellerEvents, err := db.Events.Where(ant.Eq(&models.Events.PlayerID, seller.ID)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var moved []*models.Event
	for _, e := range buyerEvents {
		if e.Kind == string(ledger.KindCardMoved) {
			moved = append(moved, e)
		}
	}
	if len(moved) != 1 {
		t.Fatalf("%d card.moved events for the buyer, want 1", len(moved))
	}
	m := moved[0]
	if m.CardID == nil || *m.CardID != card.ID {
		t.Errorf("card.moved CardID = %v, want %s", m.CardID, card.ID)
	}
	if m.OtherPlayerID == nil || *m.OtherPlayerID != seller.ID {
		t.Errorf("card.moved OtherPlayerID = %v, want %s", m.OtherPlayerID, seller.ID)
	}
	if m.Data["how"] != "market" || m.Data["from"] != seller.ID {
		t.Errorf("card.moved data = %v, want how market, from %s", m.Data, seller.ID)
	}
	if m.Data["type"] != "ruby" {
		t.Errorf("card.moved data.type = %v, want ruby", m.Data["type"])
	}

	var soldFor, soldBy []*models.Event
	for _, e := range sellerEvents {
		if e.Kind == string(ledger.KindListingSold) {
			soldFor = append(soldFor, e)
		}
	}
	for _, e := range buyerEvents {
		if e.Kind == string(ledger.KindListingSold) {
			soldBy = append(soldBy, e)
		}
	}
	if len(soldFor) != 1 || len(soldBy) != 1 {
		t.Fatalf("%d listing.sold rows for the seller and %d for the buyer, want one of each",
			len(soldFor), len(soldBy))
	}
	for _, e := range []*models.Event{soldFor[0], soldBy[0]} {
		if got := jsonFloat(t, e.Data["price"]); got != 100 {
			t.Errorf("listing.sold data.price = %v, want 100", got)
		}
		wantFee := float64(100 - sellerShare(100))
		if got := jsonFloat(t, e.Data["fee"]); got != wantFee {
			t.Errorf("listing.sold data.fee = %v, want %v", got, wantFee)
		}
	}
	if soldFor[0].OtherPlayerID == nil || *soldFor[0].OtherPlayerID != buyer.ID {
		t.Errorf("seller row OtherPlayerID = %v, want %s", soldFor[0].OtherPlayerID, buyer.ID)
	}
	if soldBy[0].OtherPlayerID == nil || *soldBy[0].OtherPlayerID != seller.ID {
		t.Errorf("buyer row OtherPlayerID = %v, want %s", soldBy[0].OtherPlayerID, seller.ID)
	}
}

// jsonFloat reads a number out of a jsonb column: ant decodes numbers in a
// map[string]any as json.Number, so an interface holds text until converted.
func jsonFloat(t *testing.T, v any) float64 {
	t.Helper()

	number, ok := v.(json.Number)
	if !ok {
		t.Fatalf("got %T(%v) from jsonb, want a JSON number", v, v)
	}
	out, err := number.Float64()
	if err != nil {
		t.Fatalf("%v is not a number: %v", number, err)
	}
	return out
}

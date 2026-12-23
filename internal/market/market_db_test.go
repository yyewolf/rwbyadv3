package market

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const testBackpack = 20

// stubRest answers the rest calls the market makes: the bot's user for the
// footers, and a refusal for the DM channel. Everything else panics: it must
// not be called.
type stubRest struct{ rest.Rest }

func (stubRest) GetCurrentUser(string, ...rest.RequestOpt) (*discord.OAuth2User, error) {
	return &discord.OAuth2User{User: discord.User{ID: 1, Username: "test-bot", Discriminator: "0"}}, nil
}

func (stubRest) CreateDMChannel(snowflake.ID, ...rest.RequestOpt) (*discord.DMChannel, error) {
	return nil, errors.New("no DMs in tests")
}

// testService is the market over TEST_DATABASE_URL, with a card library of
// one card. No worker runs here: what it queues stays queued.
func testService(t *testing.T) *Service {
	t.Helper()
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

	old := cards.Cards
	cards.Cards = map[string]*cards.Card{"ruby": {ID: "ruby", Name: "Ruby Rose"}}
	t.Cleanup(func() { cards.Cards = old })

	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	cfg := &env.Config{}
	cfg.App.BackpackSize = testBackpack
	return New(&deps.Deps{
		DB: db, Jobs: jc, Workers: workers, Events: events.New(), Config: cfg,
		Client: &bot.Client{Rest: stubRest{}},
	})
}

var playerSeq atomic.Uint64

func newPlayer(t *testing.T, db *models.DB, liens int64) *models.Player {
	t.Helper()
	// Two players of one millisecond still get their own id.
	id := snowflake.New(time.Now()) + snowflake.ID(playerSeq.Add(1)%4096)
	p := models.NewPlayer(id.String(), "market-test")
	p.Liens = liens
	if err := db.Players.Insert(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Listings.Where(ant.Eq(&models.Listings.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Auctions.Where(ant.Eq(&models.Auctions.PlayerID, p.ID)).Delete(ctx)
		_ = db.UpdatePlayer(ctx, p.ID, ant.Set(&models.Players.SelectedCardID, (*uuid.UUID)(nil)))
		_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Delete(ctx)
	})
	return p
}

func newCard(t *testing.T, db *models.DB, owner *models.Player, available bool) *models.Card {
	t.Helper()
	card := &models.Card{
		PlayerID: owner.ID, CardType: "ruby", Available: available, Level: 1,
		Metadata: models.CardMetadata{Location: "inventory"}, OwnedAt: time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(t.Context(), card); err != nil {
		t.Fatal(err)
	}
	return card
}

func playerOf(t *testing.T, db *models.DB, id string) *models.Player {
	t.Helper()
	p, err := db.Players.Find(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func cardOf(t *testing.T, db *models.DB, id uuid.UUID) *models.Card {
	t.Helper()
	c, err := db.Cards.Find(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

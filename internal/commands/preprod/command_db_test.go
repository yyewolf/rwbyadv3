package preprod

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func testDB(t *testing.T) *models.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if err := models.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}

	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	return db
}

// The backpacks subcommand must set the backpack level and leave the
// player's Liens alone.
func TestPreprodBackpacksSetsBackpackLevel(t *testing.T) {
	db := testDB(t)

	const id = "900000000000000140"
	player := models.NewPlayer(id, "preprod-db-test")
	player.Liens = 500
	if err := db.Players.Insert(t.Context(), player); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(context.Background())
	})

	router := handler.New()
	router.Error(func(_ *handler.InteractionEvent, err error) { t.Error(err) })
	PreprodCommand(&deps.Deps{DB: db}).Register(router)

	interaction, err := discord.UnmarshalInteraction([]byte(`{
		"id": "1", "application_id": "2", "type": 2, "token": "t", "version": 1,
		"channel": {"id": "3", "type": 1},
		"user": {"id": "` + id + `", "username": "tester"},
		"data": {"id": "4", "name": "preprod", "type": 1, "options": [
			{"type": 1, "name": "backpacks", "options": [{"type": 4, "name": "backpacks", "value": 3}]}
		]}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	router.OnEvent(&events.InteractionCreate{
		Interaction: interaction,
		Respond: func(discord.InteractionResponseType, discord.InteractionResponseData, ...rest.RequestOpt) error {
			return nil
		},
	})

	got, err := db.LoadPlayer(t.Context(), snowflake.MustParse(id))
	if err != nil {
		t.Fatal(err)
	}
	if got.BackpackLevel != 3 {
		t.Errorf("BackpackLevel = %d, want 3", got.BackpackLevel)
	}
	if got.Liens != 500 {
		t.Errorf("Liens = %d, want 500", got.Liens)
	}
}

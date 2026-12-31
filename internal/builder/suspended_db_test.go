package builder_test

import (
	"bytes"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestInteractionRefusesSuspended: no command runs for a suspended player.
func TestInteractionRefusesSuspended(t *testing.T) {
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
	d := newStubDeps()
	if d.DB, err = models.Open(pool, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}

	// 42 is who the test event comes from.
	if _, err := d.DB.Players.Upsert(ctx, models.NewPlayer("42", "ruby-fan"), ant.OnConflict(&models.Players.ID).DoNothing()); err != nil {
		t.Fatal(err)
	}
	for _, suspended := range []bool{true, false} {
		set := ant.Set(&models.Players.SuspendedUntil, &models.SuspendedForGood)
		if !suspended {
			set = ant.Set(&models.Players.SuspendedUntil, nil)
		}
		if err := d.DB.UpdatePlayer(ctx, "42", set); err != nil {
			t.Fatal(err)
		}

		var buf bytes.Buffer
		var responds []recordedRespond
		ran := false
		next := func(*handler.InteractionEvent) error { ran = true; return nil }
		if err := builder.Interaction(d)(next)(newTestEvent(t, &buf, &responds, nil)); err != nil {
			t.Fatal(err)
		}
		if ran == suspended {
			t.Errorf("suspended %v: the command ran = %v", suspended, ran)
		}
		if !suspended {
			continue
		}
		if len(responds) != 1 {
			t.Fatalf("%d responses, want 1", len(responds))
		}
		if m, _ := responds[0].data.(discord.MessageCreate); !strings.Contains(m.Content, "account is suspended") {
			t.Errorf("the player reads %q", m.Content)
		}
	}
}

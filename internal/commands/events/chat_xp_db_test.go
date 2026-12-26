package events

import (
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestChatXPDailyCap: chat pays the selected card and the player once per
// call up to chatXPDailyCap a day, then nothing, and a player without a
// selected card is never charged a paid message.
func TestChatXPDailyCap(t *testing.T) {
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
	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	player := models.NewPlayer(snowflake.New(time.Now()).String(), "chat-xp-db-test")
	if err := db.Players.Insert(ctx, player); err != nil {
		t.Fatal(err)
	}

	paid, err := payChatXP(ctx, db, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), player.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if paid.paid {
		t.Fatal("a player without a selected card was paid")
	}

	card := &models.Card{
		PlayerID:        player.ID,
		CardType:        "ruby",
		Available:       true,
		Level:           1,
		IndividualValue: 50,
		Metadata:        models.CardMetadata{Location: "inventory"},
		OwnedAt:         time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdatePlayer(ctx, player.ID, ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
		t.Fatal(err)
	}

	for i := range chatXPDailyCap {
		paid, err := payChatXP(ctx, db, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), player.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if !paid.paid || paid.xp <= 0 {
			t.Fatalf("message %d was not paid: %+v", i+1, paid)
		}
	}
	paid, err = payChatXP(ctx, db, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), player.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if paid.paid {
		t.Fatalf("message %d was paid past the daily cap", chatXPDailyCap+1)
	}

	limits, err := db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, player.ID)).Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if limits.ChatXPRewardedToday != chatXPDailyCap {
		t.Errorf("rewarded today = %d, want %d", limits.ChatXPRewardedToday, chatXPDailyCap)
	}
	saved, err := db.Cards.Find(ctx, card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Level <= 1 && saved.ExperiencePoints == 0 {
		t.Error("the card gained no XP")
	}
}

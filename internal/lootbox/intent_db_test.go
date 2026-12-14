package lootbox

import (
	"context"
	"testing"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// intentNow pins the intent's clock.
var intentNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// cleanupIntent drops the player's intent rows when the test ends.
func cleanupIntent(t *testing.T, db *models.DB, playerID string) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = db.BoxIntents.Where(ant.Eq(&models.BoxIntents.PlayerID, playerID)).Delete(context.Background())
	})
}

// TestIntentTakeLandingOnce: the first landing claims the intent, and a
// second take finds it already landed.
func TestIntentTakeLandingOnce(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	playerID := "intent-landing"
	cleanupIntent(t, db, playerID)

	if err := SetIntent(ctx, db, playerID, "chan-1", intentNow); err != nil {
		t.Fatal(err)
	}

	landed, err := TakeLanding(ctx, db, playerID, intentNow)
	if err != nil {
		t.Fatal(err)
	}
	if !landed {
		t.Fatal("first TakeLanding = false, want true")
	}

	landed, err = TakeLanding(ctx, db, playerID, intentNow)
	if err != nil {
		t.Fatal(err)
	}
	if landed {
		t.Fatal("second TakeLanding = true, want false")
	}
}

// TestIntentLandingExpires: landing an intent past LandingLifetime is
// refused, though its channel still announces.
func TestIntentLandingExpires(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	playerID := "intent-landing-expired"
	cleanupIntent(t, db, playerID)

	if err := SetIntent(ctx, db, playerID, "chan-1", intentNow); err != nil {
		t.Fatal(err)
	}

	landed, err := TakeLanding(ctx, db, playerID, intentNow.Add(LandingLifetime+time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if landed {
		t.Fatal("landing an expired intent = true, want false")
	}
	channel, err := AnnounceChannel(ctx, db, playerID, intentNow.Add(LandingLifetime+time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if channel != "chan-1" {
		t.Fatalf("AnnounceChannel past the landing = %q, want chan-1", channel)
	}
}

// TestIntentDropsTradeIntent: a /open replaces a pending trade intent, so
// the Activity lands on the boxes, not on a trade from an earlier launch.
func TestIntentDropsTradeIntent(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	playerID := "intent-drops-trade"
	cleanupIntent(t, db, playerID)
	t.Cleanup(func() {
		_, _ = db.TradeIntents.Where(ant.Eq(&models.TradeIntents.PlayerID, playerID)).Delete(context.Background())
	})

	if err := db.TradeIntents.Insert(ctx, &models.TradeIntent{PlayerID: playerID, CreatedAt: intentNow}); err != nil {
		t.Fatal(err)
	}
	if err := SetIntent(ctx, db, playerID, "chan-1", intentNow); err != nil {
		t.Fatal(err)
	}

	n, err := db.TradeIntents.Where(ant.Eq(&models.TradeIntents.PlayerID, playerID)).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("trade intents after /open = %d, want 0", n)
	}
}

// TestIntentAnnounceChannel: the channel stays readable after landing —
// the row is not deleted — until IntentLifetime passes.
func TestIntentAnnounceChannel(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	playerID := "intent-announce"
	cleanupIntent(t, db, playerID)

	if err := SetIntent(ctx, db, playerID, "chan-1", intentNow); err != nil {
		t.Fatal(err)
	}
	if _, err := TakeLanding(ctx, db, playerID, intentNow); err != nil {
		t.Fatal(err)
	}

	channel, err := AnnounceChannel(ctx, db, playerID, intentNow.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if channel != "chan-1" {
		t.Fatalf("channel = %q, want chan-1", channel)
	}

	channel, err = AnnounceChannel(ctx, db, playerID, intentNow.Add(61*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if channel != "" {
		t.Fatalf("channel at now+61m = %q, want none", channel)
	}
}

// TestIntentAnnounceWithoutIntent: no intent row means no channel, and no
// error.
func TestIntentAnnounceWithoutIntent(t *testing.T) {
	db := testDB(t)
	playerID := "intent-announce-none"
	cleanupIntent(t, db, playerID)

	channel, err := AnnounceChannel(t.Context(), db, playerID, intentNow)
	if err != nil {
		t.Fatal(err)
	}
	if channel != "" {
		t.Fatalf("channel = %q, want none", channel)
	}
}

// TestIntentReset: a second SetIntent starts a fresh intent, so landing
// works again and the new channel wins.
func TestIntentReset(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	playerID := "intent-reset"
	cleanupIntent(t, db, playerID)

	if err := SetIntent(ctx, db, playerID, "chan-1", intentNow); err != nil {
		t.Fatal(err)
	}
	landed, err := TakeLanding(ctx, db, playerID, intentNow)
	if err != nil {
		t.Fatal(err)
	}
	if !landed {
		t.Fatal("first landing = false, want true")
	}

	if err := SetIntent(ctx, db, playerID, "chan-2", intentNow.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	landed, err = TakeLanding(ctx, db, playerID, intentNow.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !landed {
		t.Fatal("landing after the reset = false, want true")
	}

	channel, err := AnnounceChannel(ctx, db, playerID, intentNow.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if channel != "chan-2" {
		t.Fatalf("channel = %q, want chan-2", channel)
	}
}

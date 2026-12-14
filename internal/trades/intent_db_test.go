package trades

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func intentPlayer(t *testing.T, s *Service) *models.Player {
	t.Helper()
	p := newPlayer(t, s.DB, 0)
	t.Cleanup(func() {
		_, _ = s.DB.TradeIntents.Where(ant.Eq(&models.TradeIntents.PlayerID, p.ID)).Delete(context.Background())
	})
	return p
}

func TestIntentTakeOnce(t *testing.T) {
	s, _ := newService(t)
	p := intentPlayer(t, s)
	target := "target-1"

	if err := s.SetIntent(t.Context(), p.ID, &target, nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.TakeIntent(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.TargetID == nil || *got.TargetID != target {
		t.Fatalf("first take = %+v, want target %q", got, target)
	}
	got, err = s.TakeIntent(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("second take = %+v, want nil", got)
	}
}

func TestIntentExpires(t *testing.T) {
	s, _ := newService(t)
	p := intentPlayer(t, s)

	if err := s.SetIntent(t.Context(), p.ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return testNow.Add(IntentLifetime + time.Minute) }
	got, err := s.TakeIntent(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("take of an 11 minute old intent = %+v, want nil", got)
	}
}

func TestIntentReplaces(t *testing.T) {
	s, _ := newService(t)
	p := intentPlayer(t, s)
	target := "target-1"
	id := uuid.New()

	if err := s.SetIntent(t.Context(), p.ID, &target, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetIntent(t.Context(), p.ID, nil, &id); err != nil {
		t.Fatal(err)
	}
	got, err := s.TakeIntent(t.Context(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.TargetID != nil || got.TradeID == nil || *got.TradeID != id {
		t.Fatalf("take = %+v, want only trade %s", got, id)
	}
}

// TestIntentSpendsBoxLanding: a trade launch spends a pending /open landing,
// so the Activity cannot open on the boxes instead of the offer. The box
// intent row stays, for its announcements.
func TestIntentSpendsBoxLanding(t *testing.T) {
	s, _ := newService(t)
	p := intentPlayer(t, s)
	t.Cleanup(func() {
		_, _ = s.DB.BoxIntents.Where(ant.Eq(&models.BoxIntents.PlayerID, p.ID)).Delete(context.Background())
	})

	box := &models.BoxIntent{PlayerID: p.ID, ChannelID: "chan-1", Landed: false, CreatedAt: s.now()}
	if err := s.DB.BoxIntents.Insert(t.Context(), box); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	if err := s.SetIntent(t.Context(), p.ID, nil, &id); err != nil {
		t.Fatal(err)
	}

	got, err := s.DB.BoxIntents.Where(ant.Eq(&models.BoxIntents.PlayerID, p.ID)).First(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Landed {
		t.Fatal("box intent after a trade launch: landed = false, want true")
	}
}

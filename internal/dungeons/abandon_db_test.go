package dungeons

import (
	"testing"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestAbandonFinishesIdleRuns: the abandon job ends the active runs whose
// player has not been seen for over 30 minutes as knockouts — half of each
// taken kind, rounded down — and leaves the runs seen recently alone.
func TestAbandonFinishesIdleRuns(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	pIdle, cardIdle := startPlayer(t, db)
	pFresh, cardFresh := startPlayer(t, db)

	idle := insertRun(t, db, pIdle.ID, cardIdle.ID)
	if err := Save(ctx, db, idle.ID, idle.Room, idle.HP, []int{0, 1, 2}, nil, startPickups); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Dungeons.
		Where(ant.Eq(&models.Dungeons.ID, idle.ID)).
		Update(ctx, ant.Set(&models.Dungeons.LastSeenAt, time.Now().Add(-31*time.Minute))); err != nil {
		t.Fatal(err)
	}

	fresh := insertRun(t, db, pFresh.ID, cardFresh.ID)
	if err := Save(ctx, db, fresh.ID, fresh.Room, fresh.HP, []int{0, 1}, nil, startPickups); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Dungeons.
		Where(ant.Eq(&models.Dungeons.ID, fresh.ID)).
		Update(ctx, ant.Set(&models.Dungeons.LastSeenAt, time.Now().Add(-5*time.Minute))); err != nil {
		t.Fatal(err)
	}

	idleLiensBefore := liensOf(t, db, pIdle.ID)
	freshLiensBefore := liensOf(t, db, pFresh.ID)

	ended, err := AbandonIdle(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if len(ended) != 1 || ended[0].ID != idle.ID {
		t.Fatalf("AbandonIdle ended %d runs, want only the idle one", len(ended))
	}

	row, err := db.Dungeons.Find(ctx, idle.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.DungeonLost || row.EndedAt == nil {
		t.Fatalf("idle run = status %q, ended %v; want lost with a time", row.Status, row.EndedAt)
	}
	if got := liensOf(t, db, pIdle.ID); got != idleLiensBefore+75 {
		t.Fatalf("liens = %d, want %d: half of the 151 taken, rounded down", got, idleLiensBefore+75)
	}
	boxes := lootBoxesOf(t, db, pIdle.ID)
	if boxes[models.LootBoxClassic] != 2 {
		t.Fatalf("loot boxes = %v, want 2 classic: half of four", boxes)
	}

	row, err = db.Dungeons.Find(ctx, fresh.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.DungeonActive || row.EndedAt != nil {
		t.Fatalf("fresh run = status %q, ended %v; want still active", row.Status, row.EndedAt)
	}
	if got := liensOf(t, db, pFresh.ID); got != freshLiensBefore {
		t.Fatalf("liens = %d, want %d: the fresh run pays nothing", got, freshLiensBefore)
	}
	if !row.LastSeenAt.Before(time.Now().Add(-4 * time.Minute)) {
		t.Fatalf("LastSeenAt = %v, want untouched", row.LastSeenAt)
	}
}

// TestAbandonIdlePaysNoDust: an idle-abandoned run's taken crystal pays
// nothing — the Dust balance and the ledger are untouched, while the Liens
// keep their half.
func TestAbandonIdlePaysNoDust(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	pIdle, cardIdle := startPlayer(t, db)

	idle := insertRun(t, db, pIdle.ID, cardIdle.ID)
	taken := append(append([]models.DungeonPickup(nil), startPickups...),
		models.DungeonPickup{ID: "r4-d", Kind: "dust", Amount: 2},
	)
	if err := Save(ctx, db, idle.ID, idle.Room, idle.HP, []int{0, 1, 2}, nil, taken); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Dungeons.
		Where(ant.Eq(&models.Dungeons.ID, idle.ID)).
		Update(ctx, ant.Set(&models.Dungeons.LastSeenAt, time.Now().Add(-31*time.Minute))); err != nil {
		t.Fatal(err)
	}

	dustBefore := dustOf(t, db, pIdle.ID)
	idleLiensBefore := liensOf(t, db, pIdle.ID)

	ended, err := AbandonIdle(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if len(ended) != 1 || ended[0].ID != idle.ID {
		t.Fatalf("AbandonIdle ended %d runs, want only the idle one", len(ended))
	}

	if got := dustOf(t, db, pIdle.ID); got != dustBefore {
		t.Fatalf("dust = %d, want %d: an abandoned run pays none", got, dustBefore)
	}
	if evs := dustChangesOf(t, db, pIdle.ID); len(evs) != 0 {
		t.Fatalf("%d dust.change rows, want 0", len(evs))
	}
	if got := liensOf(t, db, pIdle.ID); got != idleLiensBefore+75 {
		t.Fatalf("liens = %d, want %d: the Liens still pay half", got, idleLiensBefore+75)
	}
}

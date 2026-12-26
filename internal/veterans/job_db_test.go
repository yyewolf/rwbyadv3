package veterans

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

// testDeps opens the models and a job queue over the disposable database
// TEST_DATABASE_URL points at, with the migrations applied. The job client
// queues without running, so the send_dm jobs pile up for the tests to
// count.
func testDeps(t *testing.T) (Deps, *pgxpool.Pool) {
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

	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	jc, workers, err := jobs.New(pool)
	if err != nil {
		t.Fatal(err)
	}

	d := Deps{DB: db, Jobs: jc, Config: &env.Config{}}
	// The DM worker registers on the same bundle: DispatchDm refuses to
	// insert a job kind the client does not know.
	notifications.RegisterWorkers(workers, notifications.Deps{Rand: lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), DB: d.DB, Config: d.Config, Jobs: d.Jobs})

	return d, pool
}

// dmJobs counts the send_dm jobs queued for a player and returns their
// serialized arguments, so a test can look for the welcome text.
func dmJobs(t *testing.T, pool *pgxpool.Pool, playerID string) []string {
	t.Helper()

	rows, err := pool.Query(t.Context(),
		`SELECT args::text FROM public.river_job WHERE kind = 'send_dm' AND args->>'player_id' = $1 ORDER BY id`,
		playerID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var args []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			t.Fatal(err)
		}
		args = append(args, a)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return args
}

// clearDMJobs deletes the send_dm jobs queued for a player, at the start of
// a test that counts them and in its cleanup: the shared test database keeps
// river rows between runs, and a stale job would be counted as this run's.
func clearDMJobs(t *testing.T, pool *pgxpool.Pool, playerID string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(),
		`DELETE FROM public.river_job WHERE kind = 'send_dm' AND args->>'player_id' = $1`,
		playerID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx,
			`DELETE FROM public.river_job WHERE kind = 'send_dm' AND args->>'player_id' = $1`,
			playerID)
	})
}

// TestJobClaimsExistingPlayer: the job claims the pack of an unclaimed
// veteran who already has a v3 player — pack, badge, stamp — and queues the
// same welcome text /begin shows. A second run claims nothing more.
func TestJobClaimsExistingPlayer(t *testing.T) {
	d, pool := testDeps(t)
	ctx := t.Context()
	cs := claimTestCards()
	cards.Cards = cs
	discordID := "121212121212121212"

	clearDMJobs(t, pool, discordID)

	if (JobArgs{}).Kind() != "veterans" {
		t.Fatalf("job kind = %q, want veterans", (JobArgs{}).Kind())
	}

	claimTestPlayer(t, d.DB, discordID)
	insertVeteran(t, d.DB, discordID, "Team RWBY", "Ruby", claimNow)

	counts, err := RunJob(ctx, d, cs, claimNow)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Claimed != 1 || counts.Purged != 0 || counts.Waiting != 0 || counts.Failed != 0 {
		t.Fatalf("counts = %+v, want exactly one claim", counts)
	}

	wantPack(t, d.DB, discordID)
	if !holdsVeteran(t, d.DB, discordID) {
		t.Error("the veteran badge was not awarded")
	}
	if row := veteranRow(t, d.DB, discordID); row.ClaimedAt == nil || row.SetID != nil || row.CardName != nil {
		t.Errorf("veterans row claimed=%v set=%v card=%v, want claimed with set and card cleared",
			row.ClaimedAt, row.SetID, row.CardName)
	}

	// The DM queued for the player carries the same welcome text the
	// /begin reply adds.
	args := dmJobs(t, pool, discordID)
	if len(args) != 1 {
		t.Fatalf("%d send_dm jobs, want 1", len(args))
	}
	for _, want := range []string{
		"Welcome back, hunter. You played RWBY Adventures before",
		"Your Ruby's been waiting for you: here's a Team RWBY box.",
	} {
		if !strings.Contains(args[0], want) {
			t.Errorf("the queued DM misses %q:\n%s", want, args[0])
		}
	}

	// The worker itself runs the same job through cards.Cards.
	if err := (&JobWorker{Deps: d}).Work(ctx, &river.Job[JobArgs]{Args: JobArgs{}}); err != nil {
		t.Fatalf("JobWorker.Work: %v", err)
	}
	if got := dmJobs(t, pool, discordID); len(got) != 1 {
		t.Fatalf("%d send_dm jobs after the worker ran, want still 1", len(got))
	}

	// A second run finds the row stamped: no second pack.
	again, err := RunJob(ctx, d, cs, claimNow.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if again.Claimed != 0 || again.Purged != 0 {
		t.Fatalf("second run counts = %+v, want nothing claimed or purged", again)
	}
	wantPack(t, d.DB, discordID)
}

// TestJobSkipsNoPlayer: a row whose Discord id has no v3 player stays
// unclaimed, untouched, for a later run.
func TestJobSkipsNoPlayer(t *testing.T) {
	d, _ := testDeps(t)
	ctx := t.Context()
	cs := claimTestCards()
	discordID := "131313131313131313"

	insertVeteran(t, d.DB, discordID, "Team RWBY", "Ruby", claimNow)

	counts, err := RunJob(ctx, d, cs, claimNow)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Waiting != 1 || counts.Claimed != 0 || counts.Purged != 0 {
		t.Fatalf("counts = %+v, want the row waiting", counts)
	}

	row := veteranRow(t, d.DB, discordID)
	if row.ClaimedAt != nil {
		t.Errorf("claimed_at = %v, want nil", row.ClaimedAt)
	}
	if row.SetID == nil || *row.SetID != "Team RWBY" {
		t.Errorf("set_id = %v, want Team RWBY kept for the later claim", row.SetID)
	}
}

// TestJobPurgesExpired: an unclaimed row older than the claim window is
// deleted; a claimed row of the same age stays.
func TestJobPurgesExpired(t *testing.T) {
	d, _ := testDeps(t)
	ctx := t.Context()
	cs := claimTestCards()
	gone := "141414141414141414"
	stamped := "151515151515151515"

	oldImport := claimNow.Add(-366 * 24 * time.Hour)
	insertVeteran(t, d.DB, gone, "Team RWBY", "", oldImport)
	insertVeteran(t, d.DB, stamped, "Team JNPR", "", oldImport)
	if _, err := d.DB.Veterans.
		Where(ant.Eq(&models.Veterans.DiscordID, stamped)).
		Update(ctx, ant.Set(&models.Veterans.ClaimedAt, &oldImport)); err != nil {
		t.Fatal(err)
	}

	counts, err := RunJob(ctx, d, cs, claimNow)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Purged != 1 || counts.Claimed != 0 {
		t.Fatalf("counts = %+v, want one purge", counts)
	}

	if _, err := d.DB.Veterans.Where(ant.Eq(&models.Veterans.DiscordID, gone)).Single(ctx); !models.IsNotFound(err) {
		t.Errorf("the expired unclaimed row survived: %v", err)
	}
	if row := veteranRow(t, d.DB, stamped); row.ClaimedAt == nil {
		t.Error("the claimed old row was deleted")
	}
}

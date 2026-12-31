package monitoring

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	appenv "github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/auth"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// The prefix every operation sits under.
const prefix = "/apis/admin/monitoring"

// capture collects what the handler logs, so tests can tell a failure the
// code surfaced from one it swallowed.
type capture struct {
	mu   sync.Mutex
	logs []string
}

func (c *capture) Enabled(context.Context, slog.Level) bool { return true }

func (c *capture) Handle(_ context.Context, r slog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logs = append(c.logs, r.Message)
	return nil
}

func (c *capture) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c *capture) WithGroup(string) slog.Handler      { return c }

// logged reports whether one of the handler's ERROR records said msg.
func (e *testEnv) logged(msg string) bool {
	e.capture.mu.Lock()
	defer e.capture.mu.Unlock()
	for _, m := range e.capture.logs {
		if strings.Contains(m, msg) {
			return true
		}
	}
	return false
}

// env is one test's API over a disposable Postgres, with its config.
type testEnv struct {
	pool    *pgxpool.Pool
	db      *models.DB
	cfg     *appenv.Config
	api     humatest.TestAPI
	capture *capture
}

// newAPI registers the monitoring handler on a fresh test API. The session
// middleware comes from the shared Discord auth handler, registered on a
// throwaway mux as the web app does. It needs no database.
func newAPI(t *testing.T, d *deps.Deps) humatest.TestAPI {
	t.Helper()

	auth.NewAuthHandler(d, http.NewServeMux())
	_, tapi := humatest.New(t, huma.DefaultConfig("test", "1"))
	NewHandler(d, tapi)
	return tapi
}

// newEnv builds the handler over a scratch database of its own off
// TEST_DATABASE_URL (the tests skip without it), with the ids in adminIDs
// as the bot's admins. The tests assert whole-table counts — job states,
// dungeon wins, search results — which a test of another package running
// beside this one over the shared database would disturb.
func newEnv(t *testing.T, adminIDs ...string) *testEnv {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()

	scratch := fmt.Sprintf("monitoring_%d", time.Now().UnixNano())
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+scratch); err != nil {
		_ = admin.Close(ctx)
		t.Fatal(err)
	}
	if err := admin.Close(ctx); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parsing TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + scratch
	t.Cleanup(func() {
		cctx := context.Background()
		conn, err := pgx.Connect(cctx, dsn)
		if err != nil {
			t.Logf("could not drop %s: %v", scratch, err)
			return
		}
		defer func() { _ = conn.Close(cctx) }()
		if _, err := conn.Exec(cctx, "DROP DATABASE IF EXISTS "+scratch+" WITH (FORCE)"); err != nil {
			t.Logf("could not drop %s: %v", scratch, err)
		}
	})

	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := models.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	capture := &capture{}
	// The handler's slog calls go through the default logger: point it at
	// the capture, and restore it when the test ends.
	old := slog.Default()
	slog.SetDefault(slog.New(capture))
	t.Cleanup(func() { slog.SetDefault(old) })
	db, err := models.Open(pool, slog.New(capture))
	if err != nil {
		t.Fatal(err)
	}

	cfg := &appenv.Config{}
	cfg.AdminIDs = adminIDs

	return &testEnv{
		pool:    pool,
		db:      db,
		cfg:     cfg,
		api:     newAPI(t, &deps.Deps{Config: cfg, DB: db}),
		capture: capture,
	}
}

// makePlayer inserts a player row; zero balances write no opening events,
// so the events tests count exactly what they seed.
func (e *testEnv) makePlayer(t *testing.T, id, username string, liens, dust int64) *models.Player {
	t.Helper()

	p := models.NewPlayer(id, username)
	p.Liens = liens
	p.Dust = dust
	if err := e.db.Players.Insert(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = e.db.Events.Where(ant.Eq(&models.Events.PlayerID, id)).Delete(ctx)
		_, _ = e.db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, id)).Delete(ctx)
		_, _ = e.db.Cards.Where(ant.Eq(&models.Cards.PlayerID, id)).Delete(ctx)
		_, _ = e.db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(ctx)
	})
	return p
}

// seedEvent inserts one event row stamped at, which Record does not take.
func (e *testEnv) seedEvent(t *testing.T, ev *models.Event) {
	t.Helper()

	if ev.Data == nil {
		ev.Data = map[string]any{}
	}
	if err := e.db.Events.Insert(t.Context(), ev); err != nil {
		t.Fatal(err)
	}
}

// login mints a web session for the player, as the cookie would carry.
func (e *testEnv) login(t *testing.T, playerID string) string {
	t.Helper()

	sid, err := websession.CreateSession(t.Context(), e.db, playerID)
	if err != nil {
		t.Fatal(err)
	}
	return sid
}

// get asks the API for path, optionally with a session cookie, and decodes
// the response envelope.
func (e *testEnv) get(t *testing.T, sid, path string) (int, map[string]json.RawMessage) {
	t.Helper()

	var resp *httptest.ResponseRecorder
	if sid == "" {
		resp = e.api.Get(path)
	} else {
		resp = e.api.Get(path, "Cookie: session="+sid)
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("GET %s: %v: %s", path, err, resp.Body.String())
	}
	return resp.Code, body
}

// dataOf decodes the envelope's data into out.
func dataOf(t *testing.T, path string, body map[string]json.RawMessage, out any) {
	t.Helper()

	raw, ok := body["data"]
	if !ok {
		t.Fatalf("GET %s: no data in %s", path, body)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("GET %s: %v: %s", path, err, raw)
	}
}

// errCode reads the envelope's error code.
func errCode(t *testing.T, path string, body map[string]json.RawMessage) string {
	t.Helper()

	var e struct {
		Code string `json:"code"`
	}
	if raw, ok := body["error"]; ok {
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatalf("GET %s: %v: %s", path, err, raw)
		}
	}
	return e.Code
}

// TestNonAdminForbidden: a valid session of a player who is not in
// ADMIN_IDS is refused with 403 on every endpoint, so a non-admin never
// reads a byte.
func TestNonAdminForbidden(t *testing.T) {
	e := newEnv(t)
	p := e.makePlayer(t, "4030100", "pleb", 0, 0)
	sid := e.login(t, p.ID)

	for _, path := range []string{
		prefix + "/me",
		prefix + "/overview",
		prefix + "/events",
		prefix + "/players/" + p.ID,
	} {
		code, body := e.get(t, sid, path)
		if code != http.StatusForbidden {
			t.Errorf("GET %s = %d, want 403", path, code)
		}
		if code := errCode(t, path, body); code != "FORBIDDEN" {
			t.Errorf("GET %s error code = %q, want FORBIDDEN", path, code)
		}
	}
}

// TestNoSessionRedirects: without a session the request gets the same
// unauthorized response the RequireAuth middleware gives everywhere: a 401
// pointing the client at the Discord login for the admin redirect.
func TestNoSessionRedirects(t *testing.T) {
	e := newEnv(t, "999")

	for _, path := range []string{prefix + "/overview", prefix + "/events"} {
		code, body := e.get(t, "", path)
		if code != http.StatusUnauthorized {
			t.Errorf("GET %s = %d, want 401", path, code)
		}
		var e2 struct {
			Redirect string `json:"redirect"`
		}
		if raw, ok := body["error"]; ok {
			if err := json.Unmarshal(raw, &e2); err != nil {
				t.Fatalf("GET %s: %v: %s", path, err, raw)
			}
		}
		if want := "/auth/discord/?w=admin"; e2.Redirect != want {
			t.Errorf("GET %s redirect = %q, want %q", path, e2.Redirect, want)
		}
	}
}

// TestMeSaysAdmin: an admin's /me says so, for the page to show "not
// allowed" without probing the other endpoints.
func TestMeSaysAdmin(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	sid := e.login(t, "999")

	code, body := e.get(t, sid, prefix+"/me")
	if code != http.StatusOK {
		t.Fatalf("GET /me = %d %s", code, body)
	}
	var out struct {
		IsAdmin bool `json:"isAdmin"`
	}
	dataOf(t, "/me", body, &out)
	if !out.IsAdmin {
		t.Error("isAdmin = false for an admin")
	}
}

// TestEventsFilterAndCursor: 120 seeded events page through 50/50/20
// newest first, the cursor walks on without repeating, and the player
// filter returns only that player's events.
func TestEventsFilterAndCursor(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	a := e.makePlayer(t, "evt0100", "alice", 0, 0)
	b := e.makePlayer(t, "evt0200", "bob", 0, 0)

	// 120 daily.claimed rows no other test writes: 80 for alice, 40 for
	// bob, one second apart so the order is exact.
	base := time.Now().UTC().Add(-24 * time.Hour)
	for i := range 120 {
		player := a.ID
		if i%3 == 2 {
			player = b.ID
		}
		e.seedEvent(t, &models.Event{
			At:       base.Add(time.Duration(i) * time.Second),
			Kind:     "daily.claimed",
			Source:   "daily",
			PlayerID: player,
			Data:     map[string]any{"streak": i},
		})
	}

	sid := e.login(t, "999")

	var out struct {
		Items      []eventItem `json:"items"`
		NextCursor string      `json:"nextCursor"`
	}

	// The first page is the 50 newest, and the first one is the last seeded.
	code, body := e.get(t, sid, prefix+"/events?kind=daily.claimed&limit=50")
	if code != http.StatusOK {
		t.Fatalf("events page 1: %d %s", code, body)
	}
	dataOf(t, "events", body, &out)
	if len(out.Items) != 50 || out.NextCursor == "" {
		t.Fatalf("page 1: %d items, cursor %q, want 50 and a cursor", len(out.Items), out.NextCursor)
	}
	if out.Items[0].Kind != "daily.claimed" {
		t.Fatalf("page 1 first item = %+v", out.Items[0])
	}

	seen := map[string]bool{}
	for _, it := range out.Items {
		if seen[it.ID] {
			t.Fatalf("page 1 repeats %s", it.ID)
		}
		seen[it.ID] = true
	}

	// The next pages walk on: 50 then the last 20, and the cursor stops.
	// A slice, not a map: Go's map order is random, and the pages must be
	// walked in order.
	for _, page := range []struct {
		want int
		last bool
	}{{want: 2}, {want: 3, last: true}} {
		code, body := e.get(t, sid, prefix+"/events?kind=daily.claimed&limit=50&cursor="+out.NextCursor)
		if code != http.StatusOK {
			t.Fatalf("events page %d: %d %s", page.want, code, body)
		}
		dataOf(t, "events", body, &out)
		if page.want == 3 && len(out.Items) != 20 {
			t.Fatalf("page 3: %d items, want 20: %+v", len(out.Items), out.Items)
		}
		for _, it := range out.Items {
			if seen[it.ID] {
				t.Fatalf("page %d repeats %s", page.want, it.ID)
			}
			seen[it.ID] = true
		}
		if page.last && out.NextCursor != "" {
			t.Fatalf("page 3 leaves a cursor %q, want none", out.NextCursor)
		}
		if !page.last && out.NextCursor == "" {
			t.Fatalf("page 2 has no cursor")
		}
	}
	if len(seen) != 120 {
		t.Fatalf("%d events across the pages, want 120", len(seen))
	}

	// The player filter returns only alice's 80, over two pages.
	code, body = e.get(t, sid, prefix+"/events?player="+a.ID+"&limit=50")
	if code != http.StatusOK {
		t.Fatalf("events of alice: %d %s", code, body)
	}
	dataOf(t, "events", body, &out)
	if len(out.Items) != 50 || out.NextCursor == "" {
		t.Fatalf("alice page 1: %d items, cursor %q, want 50 and a cursor", len(out.Items), out.NextCursor)
	}
	for _, it := range out.Items {
		if it.PlayerID != a.ID {
			t.Fatalf("alice's page has %s's event %s", it.PlayerID, it.ID)
		}
	}
	cursor := out.NextCursor
	code, body = e.get(t, sid, prefix+"/events?player="+a.ID+"&limit=50&cursor="+cursor)
	if code != http.StatusOK {
		t.Fatalf("events of alice page 2: %d %s", code, body)
	}
	dataOf(t, "events", body, &out)
	if len(out.Items) != 30 || out.NextCursor != "" {
		t.Fatalf("alice page 2: %d items, cursor %q, want 30 and none", len(out.Items), out.NextCursor)
	}

	// The ref filter returns exactly the rows of one trade or listing: both
	// sides of a market sale share the RefID, an unshared ref returns its
	// one row, and a ref nobody carries returns none.
	ref := "6f1e0001-0000-4000-8000-0000000000ff"
	other := "6f1e0001-0000-4000-8000-0000000001ff"
	e.seedEvent(t, &models.Event{
		At: base.Add(time.Duration(200) * time.Second), Kind: "listing.sold", Source: "market",
		PlayerID: a.ID, RefID: &ref,
		Data: map[string]any{"price": 150},
	})
	e.seedEvent(t, &models.Event{
		At: base.Add(time.Duration(201) * time.Second), Kind: "listing.sold", Source: "market",
		PlayerID: b.ID, RefID: &ref,
		Data: map[string]any{"price": 150},
	})
	e.seedEvent(t, &models.Event{
		At: base.Add(time.Duration(202) * time.Second), Kind: "auction.won", Source: "auction",
		PlayerID: a.ID, RefID: &other,
		Data: map[string]any{"price": 320},
	})

	code, body = e.get(t, sid, prefix+"/events?ref="+ref)
	if code != http.StatusOK {
		t.Fatalf("events of ref: %d %s", code, body)
	}
	dataOf(t, "events", body, &out)
	if len(out.Items) != 2 {
		t.Fatalf("ref filter: %d items, want the trade's 2 sides: %+v", len(out.Items), out.Items)
	}
	for _, it := range out.Items {
		if it.RefID != ref {
			t.Fatalf("ref filter returned event %s with ref %q", it.ID, it.RefID)
		}
	}

	code, body = e.get(t, sid, prefix+"/events?ref="+other)
	if code != http.StatusOK {
		t.Fatalf("events of one-side ref: %d %s", code, body)
	}
	dataOf(t, "events", body, &out)
	if len(out.Items) != 1 || out.Items[0].RefID != other {
		t.Fatalf("one-side ref: %d items, want 1 (%+v)", len(out.Items), out.Items)
	}

	code, body = e.get(t, sid, prefix+"/events?ref=6f1e0001-0000-4000-8000-0000000002ff")
	if code != http.StatusOK {
		t.Fatalf("events of unknown ref: %d %s", code, body)
	}
	dataOf(t, "events", body, &out)
	if len(out.Items) != 0 {
		t.Fatalf("unknown ref: %d items, want none", len(out.Items))
	}

	// A garbage cursor is a bad request, never a wrong page.
	code, body = e.get(t, sid, prefix+"/events?cursor=garbage")
	if code != http.StatusBadRequest {
		t.Fatalf("garbage cursor: %d %s", code, body)
	}
}

// TestEconomyRejectsBadRange: a range the API does not know is a bad
// request, not a silently different window.
func TestEconomyRejectsBadRange(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	sid := e.login(t, "999")

	code, body := e.get(t, sid, prefix+"/economy?range=10d")
	if code != http.StatusBadRequest {
		t.Fatalf("economy range=10d: %d %s", code, body)
	}
}

// TestPlayerRecon: a balance bumped past the ledger shows recon.ok=false
// with the drift, a clean player's recon says ok, and an unknown player is
// a 404.
func TestPlayerRecon(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	drift := e.makePlayer(t, "recon100", "drifts", 0, 0)
	clean := e.makePlayer(t, "recon200", "clean", 0, 0)

	// A money path that bypasses the ledger: raw SQL, as the guard test
	// imagines it.
	if _, err := ant.Raw[any](e.db,
		`UPDATE players SET liens = liens + 77 WHERE id = $1`, drift.ID,
	).Exec(t.Context()); err != nil {
		t.Fatal(err)
	}

	var out struct {
		Recon struct {
			Ok         bool  `json:"ok"`
			LiensSum   int64 `json:"liensSum"`
			DustSum    int64 `json:"dustSum"`
			LiensDrift int64 `json:"liensDrift"`
			DustDrift  int64 `json:"dustDrift"`
		} `json:"recon"`
		Balances struct {
			Liens  int64 `json:"liens"`
			Escrow int64 `json:"escrow"`
			Dust   int64 `json:"dust"`
		} `json:"balances"`
	}

	sid := e.login(t, "999")

	code, body := e.get(t, sid, prefix+"/players/"+drift.ID)
	if code != http.StatusOK {
		t.Fatalf("GET players/%s: %d %s", drift.ID, code, body)
	}
	dataOf(t, "player", body, &out)
	if out.Recon.Ok {
		t.Error("recon.ok = true for a drifted player")
	}
	if out.Recon.LiensDrift != 77 {
		t.Errorf("recon.liensDrift = %d, want 77", out.Recon.LiensDrift)
	}
	if out.Recon.LiensSum != 0 {
		t.Errorf("recon.liensSum = %d, want 0 (no events)", out.Recon.LiensSum)
	}
	if out.Balances.Liens != 77 {
		t.Errorf("balances.liens = %d, want 77", out.Balances.Liens)
	}

	code, body = e.get(t, sid, prefix+"/players/"+clean.ID)
	if code != http.StatusOK {
		t.Fatalf("GET players/%s: %d %s", clean.ID, code, body)
	}
	dataOf(t, "player", body, &out)
	if !out.Recon.Ok {
		t.Errorf("recon.ok = false for a clean player: %+v", out.Recon)
	}

	code, body = e.get(t, sid, prefix+"/players/nosuchplayer")
	if code != http.StatusNotFound {
		t.Fatalf("GET players/nosuchplayer: %d, want 404", code)
	}
}

// TestPlayerReconReadFails: a database failure behind the reconciliation is
// an internal error, never a fake drift that reads as a bypassed ledger.
func TestPlayerReconReadFails(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	p := e.makePlayer(t, "recon300", "broken", 0, 0)

	// The recon read cannot succeed without its table.
	if _, err := ant.Raw[any](e.db, `DROP TABLE events`).Exec(t.Context()); err != nil {
		t.Fatal(err)
	}

	sid := e.login(t, "999")
	code, body := e.get(t, sid, prefix+"/players/"+p.ID)
	if code != http.StatusInternalServerError {
		t.Fatalf("GET players/%s with a broken events table = %d %s, want 500", p.ID, code, body)
	}
	// The reconciliation's own read failure must be logged, not swallowed:
	// nothing else in this request says why the page went down.
	if !e.logged("reconciliation") {
		t.Errorf("the recon failure was never logged: %+v", e.capture.logs)
	}
}

// TestHealthReadsJobsAndErrors: the health endpoint counts river jobs by
// state, lists the failed ones, and pages the error logs with its filters.
func TestHealthReadsJobsAndErrors(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)

	// The health endpoint reads river_job directly, so the queue's own
	// tables have to exist here.
	if err := jobs.Migrate(t.Context(), e.pool); err != nil {
		t.Fatal(err)
	}
	// A retryable job is not finalized yet; the terminal states are.
	for _, j := range []struct{ kind, state, err, finalized string }{
		{"monitor_rollup", "completed", "", "now()"},
		{"monitor_rollup", "completed", "", "now()"},
		{"monitor_alts", "discarded", `"boom"`, "now()"},
		{"monitor_alts", "retryable", `"flaky"`, "NULL"},
	} {
		if j.err == "" {
			if _, err := ant.Raw[any](e.db,
				`INSERT INTO river_job (kind, state, args, finalized_at) VALUES ($1, $2, '{}'::jsonb, `+j.finalized+`)`, j.kind, j.state,
			).Exec(t.Context()); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if _, err := ant.Raw[any](e.db,
			`INSERT INTO river_job (kind, state, args, errors, finalized_at) VALUES ($1, $2, '{}'::jsonb, ARRAY[$3::jsonb], `+j.finalized+`)`, j.kind, j.state, j.err,
		).Exec(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	base := time.Now().UTC().Add(-time.Hour)
	for i, lvl := range []string{"ERROR", "WARN", "ERROR"} {
		if err := e.db.ErrorLogs.Insert(t.Context(), &models.ErrorLog{
			At:      base.Add(time.Duration(i) * time.Second),
			Level:   lvl,
			Message: "test error " + string(rune('a'+i)),
		}); err != nil {
			t.Fatal(err)
		}
	}

	sid := e.login(t, "999")

	var out struct {
		Jobs []struct {
			State string `json:"state"`
			Count int64  `json:"count"`
		} `json:"jobs"`
		FailedJobs []struct {
			ID     string          `json:"id"`
			Kind   string          `json:"kind"`
			State  string          `json:"state"`
			Errors json.RawMessage `json:"errors"`
		} `json:"failedJobs"`
		Errors struct {
			Items []struct {
				Level   string `json:"level"`
				Message string `json:"message"`
			} `json:"items"`
			NextCursor string `json:"nextCursor"`
		} `json:"errors"`
	}

	code, body := e.get(t, sid, prefix+"/health")
	if code != http.StatusOK {
		t.Fatalf("GET health: %d %s", code, body)
	}
	dataOf(t, "health", body, &out)

	counts := map[string]int64{}
	for _, j := range out.Jobs {
		counts[j.State] = j.Count
	}
	if counts["completed"] != 2 || counts["discarded"] != 1 || counts["retryable"] != 1 {
		t.Errorf("job counts = %v, want completed 2, discarded 1, retryable 1", counts)
	}
	if len(out.FailedJobs) != 2 {
		t.Fatalf("%d failed jobs, want 2: %+v", len(out.FailedJobs), out.FailedJobs)
	}
	for _, j := range out.FailedJobs {
		if j.State != "discarded" && j.State != "retryable" {
			t.Errorf("failed job state %q", j.State)
		}
	}
	if got := string(out.FailedJobs[0].Errors); got != `["boom"]` && got != `["flaky"]` {
		t.Errorf("failed job errors = %s, want the job's own list", got)
	}
	if len(out.Errors.Items) != 3 {
		t.Fatalf("%d error logs, want 3: %+v", len(out.Errors.Items), out.Errors.Items)
	}

	// The level filter keeps only the errors, and the message filter only
	// what matches.
	code, body = e.get(t, sid, prefix+"/health?level=ERROR")
	if code != http.StatusOK {
		t.Fatalf("GET health?level=ERROR: %d %s", code, body)
	}
	dataOf(t, "health", body, &out)
	if len(out.Errors.Items) != 2 {
		t.Fatalf("%d error logs at level=ERROR, want 2", len(out.Errors.Items))
	}

	code, body = e.get(t, sid, prefix+"/health?level=warn")
	if code != http.StatusOK {
		t.Fatalf("GET health?level=warn: %d %s", code, body)
	}
	dataOf(t, "health", body, &out)
	if len(out.Errors.Items) != 1 || out.Errors.Items[0].Level != "WARN" {
		t.Fatalf("level=warn matched %+v, want the one WARN row", out.Errors.Items)
	}

	code, body = e.get(t, sid, prefix+"/health?q="+string(rune('c')))
	if code != http.StatusOK {
		t.Fatalf("GET health?q=c: %d %s", code, body)
	}
	dataOf(t, "health", body, &out)
	if len(out.Errors.Items) != 1 || out.Errors.Items[0].Message != "test error c" {
		t.Fatalf("q=c matched %+v, want test error c", out.Errors.Items)
	}

	// The cursor walks the pages: 2 then the last one.
	code, body = e.get(t, sid, prefix+"/health?limit=2")
	if code != http.StatusOK {
		t.Fatalf("GET health?limit=2: %d %s", code, body)
	}
	dataOf(t, "health", body, &out)
	if len(out.Errors.Items) != 2 || out.Errors.NextCursor == "" {
		t.Fatalf("error logs page 1: %d items, cursor %q", len(out.Errors.Items), out.Errors.NextCursor)
	}
	code, body = e.get(t, sid, prefix+"/health?limit=2&cursor="+out.Errors.NextCursor)
	if code != http.StatusOK {
		t.Fatalf("GET health page 2: %d %s", code, body)
	}
	dataOf(t, "health", body, &out)
	if len(out.Errors.Items) != 1 || out.Errors.NextCursor != "" {
		t.Fatalf("error logs page 2: %d items, cursor %q, want 1 and none", len(out.Errors.Items), out.Errors.NextCursor)
	}
}

// TestOverviewAndEconomyBuildSeries: with one day of daily_stats and today
// live, the overview and economy read the stored rows and never show a day
// behind.
func TestOverviewAndEconomyBuildSeries(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)

	yesterday := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	rows := []*models.DailyStat{
		{Day: yesterday, Metric: "supply.liens", Dimension: "", Value: 1000},
		{Day: yesterday, Metric: "supply.dust", Dimension: "", Value: 50},
		{Day: yesterday, Metric: "liens.in", Dimension: "daily", Value: 300},
		{Day: yesterday, Metric: "liens.out", Dimension: "shop", Value: -100},
		{Day: yesterday, Metric: "dust.in", Dimension: "lootbox", Value: 40},
		{Day: yesterday, Metric: "dust.out", Dimension: "shop", Value: -10},
		{Day: yesterday, Metric: "balance.p50", Dimension: "", Value: 500},
		{Day: yesterday, Metric: "balance.p90", Dimension: "", Value: 900},
		{Day: yesterday, Metric: "balance.p99", Dimension: "", Value: 990},
		{Day: yesterday, Metric: "players.active", Dimension: "", Value: 7},
		{Day: yesterday, Metric: "players.new", Dimension: "", Value: 2},
	}
	if err := e.db.DailyStats.Insert(t.Context(), rows...); err != nil {
		t.Fatal(err)
	}

	sid := e.login(t, "999")

	var overview struct {
		Headline struct {
			SupplyLiens float64 `json:"supplyLiens"`
			SupplyDust  float64 `json:"supplyDust"`
			ActiveToday float64 `json:"activeToday"`
		} `json:"headline"`
		Supply []struct {
			Day   string  `json:"day"`
			Liens float64 `json:"liens"`
			Dust  float64 `json:"dust"`
		} `json:"supply"`
		NetFlow []struct {
			Day   string  `json:"day"`
			Liens float64 `json:"liens"`
		} `json:"netFlow"`
		ActivePlayers []struct {
			Day   string  `json:"day"`
			Count float64 `json:"count"`
		} `json:"activePlayers"`
	}
	code, body := e.get(t, sid, prefix+"/overview")
	if code != http.StatusOK {
		t.Fatalf("GET overview: %d %s", code, body)
	}
	dataOf(t, "overview", body, &overview)

	if len(overview.Supply) != 2 {
		t.Fatalf("%d supply points, want yesterday and today", len(overview.Supply))
	}
	if overview.Supply[0].Day != yesterday.Format("2006-01-02") || overview.Supply[0].Liens != 1000 || overview.Supply[0].Dust != 50 {
		t.Errorf("yesterday's supply = %+v", overview.Supply[0])
	}
	if overview.Supply[1].Day != time.Now().UTC().Format("2006-01-02") {
		t.Errorf("the series does not end on today: %+v", overview.Supply[1])
	}
	// The day's net flow is the sum of its in and out rows.
	if got := overview.NetFlow[0].Liens; got != 200 {
		t.Errorf("yesterday's net flow = %v, want 200", got)
	}

	var economy struct {
		Supply []struct {
			Day string `json:"day"`
		} `json:"supply"`
		Flows []struct {
			Day    string  `json:"day"`
			Source string  `json:"source"`
			In     float64 `json:"in"`
			Out    float64 `json:"out"`
		} `json:"flows"`
		DustFlows []struct {
			Day    string  `json:"day"`
			Source string  `json:"source"`
			In     float64 `json:"in"`
			Out    float64 `json:"out"`
		} `json:"dustFlows"`
		Percentiles []struct {
			Day string  `json:"day"`
			P50 float64 `json:"p50"`
			P90 float64 `json:"p90"`
			P99 float64 `json:"p99"`
		} `json:"percentiles"`
	}
	code, body = e.get(t, sid, prefix+"/economy?range=7d")
	if code != http.StatusOK {
		t.Fatalf("GET economy: %d %s", code, body)
	}
	dataOf(t, "economy", body, &economy)

	if len(economy.Supply) != 2 {
		t.Fatalf("%d economy supply points, want 2", len(economy.Supply))
	}
	var dailyIn, shopOut bool
	for _, f := range economy.Flows {
		switch {
		case f.Source == "daily" && f.In == 300:
			dailyIn = true
		case f.Source == "shop" && f.Out == -100:
			shopOut = true
		}
	}
	if !dailyIn || !shopOut {
		t.Errorf("flows = %+v, want daily in 300 and shop out -100", economy.Flows)
	}
	// The dust faucets and sinks carry their own series, same shape.
	var lootboxIn, shopDustOut bool
	for _, f := range economy.DustFlows {
		switch {
		case f.Source == "lootbox" && f.In == 40:
			lootboxIn = true
		case f.Source == "shop" && f.Out == -10:
			shopDustOut = true
		}
	}
	if !lootboxIn || !shopDustOut {
		t.Errorf("dustFlows = %+v, want lootbox in 40 and shop out -10", economy.DustFlows)
	}
	if len(economy.Percentiles) != 2 || economy.Percentiles[0].P50 != 500 || economy.Percentiles[0].P90 != 900 || economy.Percentiles[0].P99 != 990 {
		t.Errorf("percentiles = %+v", economy.Percentiles)
	}
}

// TestAltsListsPairs: the pair flags come back score first, with both
// players' names beside the ids.
func TestAltsListsPairs(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	e.makePlayer(t, "alt0100", "farmer", 0, 0)
	e.makePlayer(t, "alt0200", "main", 0, 0)
	e.makePlayer(t, "alt0300", "farmer2", 0, 0)
	e.makePlayer(t, "alt0400", "main2", 0, 0)

	if err := e.db.PairFlags.Insert(t.Context(),
		&models.PairFlag{
			GiverID: "alt0200", ReceiverID: "alt0100",
			Score: 2.5, GivenValue: 10000, ReceivedValue: 100,
			OneWay: 0.99, IncomeShare: 0.9,
			GiverAgeDays: 3, GiverLevel: 2, GiverDaysActive: 4,
			ComputedAt: time.Now(),
		},
		&models.PairFlag{
			GiverID: "alt0400", ReceiverID: "alt0300",
			Score: 1.0, GivenValue: 5000, ReceivedValue: 500,
			OneWay: 0.9, IncomeShare: 0.8,
			GiverAgeDays: 5, GiverLevel: 3, GiverDaysActive: 6,
			ComputedAt: time.Now(),
		},
	); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = ant.Raw[any](e.db, `DELETE FROM pair_flags`).Exec(context.Background())
	})

	sid := e.login(t, "999")
	code, body := e.get(t, sid, prefix+"/alts")
	if code != http.StatusOK {
		t.Fatalf("GET alts: %d %s", code, body)
	}
	var out struct {
		Items []struct {
			GiverID      string  `json:"giverId"`
			GiverName    string  `json:"giverName"`
			ReceiverID   string  `json:"receiverId"`
			ReceiverName string  `json:"receiverName"`
			Score        float64 `json:"score"`
		} `json:"items"`
	}
	dataOf(t, "alts", body, &out)
	if len(out.Items) != 2 {
		t.Fatalf("%d pairs, want 2", len(out.Items))
	}
	if out.Items[0].Score != 2.5 || out.Items[0].GiverID != "alt0200" {
		t.Errorf("first pair = %+v, want the higher score first", out.Items[0])
	}
	if out.Items[0].GiverName != "main" || out.Items[0].ReceiverName != "farmer" {
		t.Errorf("names = %q → %q, want main → farmer", out.Items[0].GiverName, out.Items[0].ReceiverName)
	}
}

// TestPlayerListsCardsBadgesAndTrades: the player drill-down counts the
// cards by rarity, ranks the top cards by value, lists the badges with
// their names, and the trades of either side.
func TestPlayerListsCardsBadgesAndTrades(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	p := e.makePlayer(t, "rich0100", "rich", 0, 0)
	other := e.makePlayer(t, "rich0200", "other", 0, 0)

	if _, err := e.db.CardTypes.Upsert(t.Context(), &models.CardType{ID: "ruby", Name: "Ruby Rose"}, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}
	if err := e.db.Cards.Insert(t.Context(),
		&models.Card{PlayerID: p.ID, CardType: "ruby", Rarity: 4, Level: 10, Available: true, OwnedAt: time.Now()},
		&models.Card{PlayerID: p.ID, CardType: "ruby", Rarity: 0, Level: 1, Available: true, OwnedAt: time.Now()},
		&models.Card{PlayerID: p.ID, CardType: "ruby", Rarity: 0, Level: 2, Available: true, OwnedAt: time.Now()},
	); err != nil {
		t.Fatal(err)
	}
	if err := e.db.PlayerBadges.Insert(t.Context(), &models.PlayerBadge{
		PlayerID: p.ID, BadgeID: "veteran", EarnedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	trade := &models.Trade{InitiatorID: other.ID, ReceiverID: p.ID, Status: models.TradeAccepted, ExpiresAt: time.Now().Add(time.Hour)}
	if err := e.db.Trades.Insert(t.Context(), trade); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = e.db.Trades.Where(ant.Eq(&models.Trades.ID, trade.ID)).Delete(ctx)
	})

	sid := e.login(t, "999")
	code, body := e.get(t, sid, prefix+"/players/"+p.ID)
	if code != http.StatusOK {
		t.Fatalf("GET players/%s: %d %s", p.ID, code, body)
	}
	var out struct {
		Cards struct {
			CountByRarity []struct {
				Rarity string `json:"rarity"`
				Count  int64  `json:"count"`
			} `json:"countByRarity"`
			Top []struct {
				CardType string `json:"cardType"`
				Name     string `json:"name"`
				Rarity   int    `json:"rarity"`
			} `json:"top"`
		} `json:"cards"`
		Badges []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"badges"`
		Trades []struct {
			ID          string `json:"id"`
			InitiatorID string `json:"initiatorId"`
			ReceiverID  string `json:"receiverId"`
		} `json:"trades"`
		Counterparties []struct {
			PlayerID string `json:"playerId"`
			Count    int64  `json:"count"`
		} `json:"counterparties"`
	}
	dataOf(t, "player", body, &out)

	if len(out.Cards.CountByRarity) != 2 {
		t.Fatalf("%d rarities, want 2: %+v", len(out.Cards.CountByRarity), out.Cards.CountByRarity)
	}
	if out.Cards.CountByRarity[0].Rarity != "0" || out.Cards.CountByRarity[0].Count != 2 {
		t.Errorf("rarity 0 = %+v, want 2 cards", out.Cards.CountByRarity[0])
	}
	if out.Cards.CountByRarity[1].Rarity != "4" || out.Cards.CountByRarity[1].Count != 1 {
		t.Errorf("rarity 4 = %+v, want 1 card", out.Cards.CountByRarity[1])
	}
	if len(out.Cards.Top) != 3 {
		t.Fatalf("%d top cards, want all 3", len(out.Cards.Top))
	}
	if out.Cards.Top[0].Name != "Ruby Rose" {
		t.Errorf("top card = %+v, want the card type's name", out.Cards.Top[0])
	}
	if len(out.Badges) != 1 || out.Badges[0].ID != "veteran" || out.Badges[0].Name != "Veteran" {
		t.Errorf("badges = %+v, want the Veteran badge", out.Badges)
	}
	if len(out.Trades) != 1 || out.Trades[0].ReceiverID != p.ID {
		t.Errorf("trades = %+v, want the one trade", out.Trades)
	}

	// The search finds the player by name and by id.
	code, body = e.get(t, sid, prefix+"/players?q=rich")
	if code != http.StatusOK {
		t.Fatalf("GET players?q=rich: %d %s", code, body)
	}
	type playerRow struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	var list struct {
		Items      []playerRow `json:"items"`
		NextCursor string      `json:"nextCursor"`
	}
	dataOf(t, "players", body, &list)
	if len(list.Items) != 2 || !slices.ContainsFunc(list.Items, func(i playerRow) bool { return i.ID == p.ID }) {
		t.Errorf("players?q=rich = %+v, want rich and other", list.Items)
	}
	code, body = e.get(t, sid, prefix+"/players?q="+other.ID)
	if code != http.StatusOK {
		t.Fatalf("GET players by id: %d %s", code, body)
	}
	dataOf(t, "players", body, &list)
	if len(list.Items) != 1 || list.Items[0].ID != other.ID {
		t.Errorf("players?q=<id> = %+v, want the one player", list.Items)
	}
}

// TestPlayerSearchEscapesLike: an underscore in the query matches itself,
// never any character, the way Discord usernames are written.
func TestPlayerSearchEscapesLike(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	e.makePlayer(t, "like0100", "foo_bar", 0, 0)
	e.makePlayer(t, "like0200", "fooXbar", 0, 0)

	sid := e.login(t, "999")
	code, body := e.get(t, sid, prefix+"/players?q=foo_bar")
	if code != http.StatusOK {
		t.Fatalf("GET players?q=foo_bar: %d %s", code, body)
	}
	type playerRow struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	}
	var list struct {
		Items []playerRow `json:"items"`
	}
	dataOf(t, "players", body, &list)
	if len(list.Items) != 1 || list.Items[0].ID != "like0100" {
		t.Errorf("players?q=foo_bar = %+v, want only foo_bar", list.Items)
	}
}

// TestHealthFailedJobsByFailureTime: the failed jobs are the most recently
// failed ones, not the most recently created.
func TestHealthFailedJobsByFailureTime(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)

	if err := jobs.Migrate(t.Context(), e.pool); err != nil {
		t.Fatal(err)
	}
	// An old job that only just failed fails later than a new one that
	// failed an hour ago.
	if _, err := ant.Raw[any](e.db,
		`INSERT INTO river_job (kind, state, args, errors, finalized_at, created_at)
		 VALUES ('old_job', 'discarded', '{}'::jsonb, ARRAY[?::jsonb], now(), now() - interval '48 hours')`, `"late"`,
	).Exec(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := ant.Raw[any](e.db,
		`INSERT INTO river_job (kind, state, args, errors, finalized_at, created_at)
		 VALUES ('new_job', 'discarded', '{}'::jsonb, ARRAY[?::jsonb], now() - interval '1 hour', now())`, `"early"`,
	).Exec(t.Context()); err != nil {
		t.Fatal(err)
	}

	sid := e.login(t, "999")
	code, body := e.get(t, sid, prefix+"/health")
	if code != http.StatusOK {
		t.Fatalf("GET health: %d %s", code, body)
	}
	var out struct {
		FailedJobs []struct {
			Kind   string          `json:"kind"`
			Errors json.RawMessage `json:"errors"`
		} `json:"failedJobs"`
	}
	dataOf(t, "health", body, &out)
	if len(out.FailedJobs) != 2 {
		t.Fatalf("%d failed jobs, want 2: %+v", len(out.FailedJobs), out.FailedJobs)
	}
	if out.FailedJobs[0].Kind != "old_job" {
		t.Errorf("first failed job = %s, want the one that failed last (old_job)", out.FailedJobs[0].Kind)
	}
}

// TestActivityAndCardsAndMarket: the range window and the game tables feed
// their sections, and an unknown range is refused.
func TestActivityAndCardsAndMarket(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	// The duel needs both of its fighters to exist.
	e.makePlayer(t, "4030100", "opponent", 0, 0)

	now := time.Now().UTC()
	if err := e.db.Dungeons.Insert(t.Context(),
		&models.Dungeon{PlayerID: "999", Seed: 1, Status: models.DungeonWon, GuildID: "g", ChannelID: "c", CardID: uuid.New(), LastSeenAt: now},
		&models.Dungeon{PlayerID: "999", Seed: 2, Status: models.DungeonLost, GuildID: "g", ChannelID: "c", CardID: uuid.New(), LastSeenAt: now},
	); err != nil {
		t.Fatal(err)
	}
	if err := e.db.Duels.Insert(t.Context(),
		&models.Duel{ChallengerID: "999", OpponentID: "4030100", Status: models.DuelFinished, Seed: 1},
	); err != nil {
		t.Fatal(err)
	}
	if err := e.db.PveFights.Insert(t.Context(),
		&models.PveFight{PlayerID: "999", Kind: models.PveKindSolo, Status: models.PveFinished, Result: ptr(models.PveResultWin), Seed: 1},
	); err != nil {
		t.Fatal(err)
	}

	sid := e.login(t, "999")

	var activity struct {
		Dungeon struct {
			Games   int64   `json:"games"`
			Wins    int64   `json:"wins"`
			WinRate float64 `json:"winRate"`
		} `json:"dungeon"`
		Duel struct {
			Games int64 `json:"games"`
			Wins  int64 `json:"wins"`
		} `json:"duel"`
		Pve struct {
			Games int64 `json:"games"`
			Wins  int64 `json:"wins"`
		} `json:"pve"`
	}
	code, body := e.get(t, sid, prefix+"/activity?range=7d")
	if code != http.StatusOK {
		t.Fatalf("GET activity: %d %s", code, body)
	}
	dataOf(t, "activity", body, &activity)
	if activity.Dungeon.Games != 2 || activity.Dungeon.Wins != 1 {
		t.Errorf("dungeon = %+v, want 2 games 1 win", activity.Dungeon)
	}
	if activity.Duel.Games != 1 || activity.Duel.Wins != 0 {
		t.Errorf("duel = %+v, want 1 game 0 wins (a finished duel with no winner is a draw)", activity.Duel)
	}
	if activity.Pve.Games != 1 || activity.Pve.Wins != 1 {
		t.Errorf("pve = %+v, want 1 game 1 win", activity.Pve)
	}

	code, body = e.get(t, sid, prefix+"/cards?range=7d")
	if code != http.StatusOK {
		t.Fatalf("GET cards: %d %s", code, body)
	}
	var cardsOut struct {
		Upgrade struct {
			Spent  int64 `json:"spent"`
			Banks  int64 `json:"banks"`
			Misses int64 `json:"misses"`
		} `json:"upgrade"`
	}
	dataOf(t, "cards", body, &cardsOut)
	if cardsOut.Upgrade.Banks != 0 || cardsOut.Upgrade.Misses != 0 {
		t.Errorf("upgrade = %+v, want no sessions yet", cardsOut.Upgrade)
	}

	code, body = e.get(t, sid, prefix+"/market?range=7d")
	if code != http.StatusOK {
		t.Fatalf("GET market: %d %s", code, body)
	}
	var marketOut struct {
		Sales []struct {
			Day    string  `json:"day"`
			Count  float64 `json:"count"`
			Volume float64 `json:"volume"`
		} `json:"sales"`
		Open struct {
			Listings int64 `json:"listings"`
			Auctions int64 `json:"auctions"`
		} `json:"open"`
	}
	dataOf(t, "market", body, &marketOut)
	if marketOut.Open.Listings != 0 || marketOut.Open.Auctions != 0 {
		t.Errorf("open market = %+v, want zeros", marketOut.Open)
	}

	// Today's sales series reads the rollup metric live: one listing sale
	// (two event rows under one ref, counted once) and one auction win.
	today := time.Now().UTC().Truncate(24 * time.Hour)
	listingRef := "test-listing-1"
	e.seedEvent(t, &models.Event{
		At: today.Add(time.Hour), Kind: "listing.sold", Source: "market",
		PlayerID: "999", RefID: &listingRef, Data: map[string]any{"price": 100, "card_type": "ruby"},
	})
	e.seedEvent(t, &models.Event{
		At: today.Add(time.Hour), Kind: "listing.sold", Source: "market",
		PlayerID: "4030100", RefID: &listingRef, Data: map[string]any{"price": 100, "card_type": "ruby"},
	})
	auctionRef := "test-auction-1"
	e.seedEvent(t, &models.Event{
		At: today.Add(2 * time.Hour), Kind: "auction.won", Source: "auction",
		PlayerID: "999", RefID: &auctionRef, Data: map[string]any{"price": 250},
	})

	code, body = e.get(t, sid, prefix+"/market?range=7d")
	if code != http.StatusOK {
		t.Fatalf("GET market with sales: %d %s", code, body)
	}
	dataOf(t, "market", body, &marketOut)
	if len(marketOut.Sales) == 0 {
		t.Fatal("no sales points, want today's")
	}
	last := marketOut.Sales[len(marketOut.Sales)-1]
	if last.Day != today.Format("2006-01-02") || last.Count != 2 || last.Volume != 350 {
		t.Errorf("today's sales = %+v, want 2 sales, volume 350", last)
	}

	for _, path := range []string{prefix + "/activity?range=1d", prefix + "/cards?range=x", prefix + "/market?range=forever"} {
		code, body := e.get(t, sid, path)
		if code != http.StatusBadRequest {
			t.Errorf("GET %s = %d %s, want 400", path, code, body)
		}
	}
}

// TestActivityDustMines: the dungeon section also reports the Dust mines'
// yield — the runs that took a crystal, the crystals they picked up, what
// the ledger paid for the dungeon source, and what no one was paid for.
func TestActivityDustMines(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)

	now := time.Now().UTC()
	// The cleanups are registered before the inserts, so a failed run never
	// leaves rows behind for a later assert to trip over.
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = e.db.Dungeons.Where(ant.Eq(&models.Dungeons.PlayerID, "999")).Delete(ctx)
		_, _ = e.db.Events.Where(ant.Eq(&models.Events.PlayerID, "999")).Delete(ctx)
	})
	pickups := func(ps ...models.DungeonPickup) ant.JSON[[]models.DungeonPickup] {
		return ant.JSON[[]models.DungeonPickup]{V: ps}
	}
	if err := e.db.Dungeons.Insert(t.Context(),
		// A won run that took one crystal: found, taken, and paid.
		&models.Dungeon{PlayerID: "999", Seed: 1, Status: models.DungeonWon, GuildID: "g", ChannelID: "c", CardID: uuid.New(), LastSeenAt: now, Taken: pickups(models.DungeonPickup{ID: "m1", Kind: "dust", Amount: 1})},
		// A lost run that took a doubled crystal: taken, never paid.
		&models.Dungeon{PlayerID: "999", Seed: 2, Status: models.DungeonLost, GuildID: "g", ChannelID: "c", CardID: uuid.New(), LastSeenAt: now, Taken: pickups(models.DungeonPickup{ID: "m2", Kind: "dust", Amount: 2})},
		// A run still in flight that took its crystal: taken, not yet paid.
		&models.Dungeon{PlayerID: "999", Seed: 3, Status: models.DungeonActive, GuildID: "g", ChannelID: "c", CardID: uuid.New(), LastSeenAt: now, Taken: pickups(models.DungeonPickup{ID: "m3", Kind: "dust", Amount: 1})},
		// A won run that found no mine, and one that only took liens:
		// neither counts anywhere.
		&models.Dungeon{PlayerID: "999", Seed: 4, Status: models.DungeonWon, GuildID: "g", ChannelID: "c", CardID: uuid.New(), LastSeenAt: now},
		&models.Dungeon{PlayerID: "999", Seed: 5, Status: models.DungeonWon, GuildID: "g", ChannelID: "c", CardID: uuid.New(), LastSeenAt: now, Taken: pickups(models.DungeonPickup{ID: "m4", Kind: "liens", Amount: 100})},
	); err != nil {
		t.Fatal(err)
	}
	// The won run's crystal was credited: the dungeon's dust.change row.
	e.seedEvent(t, &models.Event{At: now, Kind: "dust.change", Source: "dungeon", PlayerID: "999", DustDelta: 1})
	// Noise that must not count as a payout: a dungeon liens drop and a
	// shop dust spend.
	e.seedEvent(t, &models.Event{At: now, Kind: "liens.change", Source: "dungeon", PlayerID: "999", LiensDelta: 40})
	e.seedEvent(t, &models.Event{At: now, Kind: "dust.change", Source: "shop", PlayerID: "999", DustDelta: -5})

	sid := e.login(t, "999")
	code, body := e.get(t, sid, prefix+"/activity?range=7d")
	if code != http.StatusOK {
		t.Fatalf("GET activity: %d %s", code, body)
	}
	var activity struct {
		DustMines struct {
			MinesFound    int64 `json:"minesFound"`
			CrystalsTaken int64 `json:"crystalsTaken"`
			CrystalsPaid  int64 `json:"crystalsPaid"`
			CrystalsLost  int64 `json:"crystalsLost"`
		} `json:"dustMines"`
	}
	dataOf(t, "activity", body, &activity)
	m := activity.DustMines
	if m.MinesFound != 3 || m.CrystalsTaken != 4 || m.CrystalsPaid != 1 || m.CrystalsLost != 2 {
		t.Errorf("dustMines = %+v, want 3 mines, 4 taken, 1 paid, 2 lost", m)
	}
}

// ptr is a small helper for the optional fields the tables carry.
func ptr[T any](v T) *T { return &v }

// TestOpenAPIDocumented: the group shows up in the OpenAPI document, so
// /apis/docs lists every endpoint of it. This needs no database.
func TestOpenAPIDocumented(t *testing.T) {
	tapi := newAPI(t, &deps.Deps{Config: &appenv.Config{}})

	paths := tapi.OpenAPI().Paths
	for _, path := range []string{
		prefix + "/me",
		prefix + "/overview",
		prefix + "/economy",
		prefix + "/events",
		prefix + "/alts",
		prefix + "/players",
		prefix + "/players/{playerId}",
		prefix + "/activity",
		prefix + "/cards",
		prefix + "/market",
		prefix + "/health",
	} {
		if _, ok := paths[path]; !ok {
			t.Errorf("the OpenAPI document does not list %s", path)
		}
	}
}

// TestOnboardingFunnel: the funnel counts the range's new players by door
// and by how far they got, each step read from what they did.
func TestOnboardingFunnel(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	e.makePlayer(t, "4040100", "rookie", 0, 0)
	old := e.makePlayer(t, "4040200", "old-timer", 0, 0)
	if err := e.db.UpdatePlayer(t.Context(), old.ID, ant.Set(&models.Players.CreatedAt, time.Now().AddDate(0, 0, -60))); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	e.seedEvent(t, &models.Event{At: now, Kind: "player.joined", Source: "begin", PlayerID: "999", Data: map[string]any{"via": "command"}})
	e.seedEvent(t, &models.Event{At: now, Kind: "player.joined", Source: "begin", PlayerID: "4040100", Data: map[string]any{"via": "activity"}})
	e.seedEvent(t, &models.Event{At: now, Kind: "box.opened", Source: "lootbox", PlayerID: "4040100"})
	if err := e.db.Dungeons.Insert(t.Context(),
		&models.Dungeon{PlayerID: "4040100", Seed: 1, Status: models.DungeonWon, GuildID: "g", ChannelID: "c", CardID: uuid.New(), LastSeenAt: now},
		// The old player's run is outside the cohort.
		&models.Dungeon{PlayerID: "4040200", Seed: 2, Status: models.DungeonWon, GuildID: "g", ChannelID: "c", CardID: uuid.New(), LastSeenAt: now},
	); err != nil {
		t.Fatal(err)
	}
	// The rookie came back the day after they started.
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO player_days (day, player_id) VALUES ($1::date, $2)`,
		now.AddDate(0, 0, 1).Format(time.DateOnly), "4040100"); err != nil {
		t.Fatal(err)
	}

	sid := e.login(t, "999")
	code, body := e.get(t, sid, prefix+"/onboarding?range=7d")
	if code != http.StatusOK {
		t.Fatalf("GET onboarding: %d %s", code, body)
	}
	var out struct {
		Started int64            `json:"started"`
		Doors   map[string]int64 `json:"doors"`
		Steps   []struct {
			Key   string `json:"key"`
			Count int64  `json:"count"`
		} `json:"steps"`
	}
	dataOf(t, "onboarding", body, &out)
	if out.Started != 2 {
		t.Errorf("started = %d, want the two players of the week", out.Started)
	}
	if out.Doors["command"] != 1 || out.Doors["activity"] != 1 || out.Doors["unknown"] != 0 {
		t.Errorf("doors = %v, want one command, one activity", out.Doors)
	}
	want := map[string]int64{"started": 2, "box": 1, "grimm": 0, "dungeon": 1, "mission": 0, "returned": 1}
	for _, st := range out.Steps {
		if st.Count != want[st.Key] {
			t.Errorf("step %s = %d, want %d", st.Key, st.Count, want[st.Key])
		}
	}
	if len(out.Steps) != len(want) {
		t.Errorf("%d steps, want %d", len(out.Steps), len(want))
	}

	if code, body := e.get(t, sid, prefix+"/onboarding?range=1y"); code != http.StatusBadRequest {
		t.Errorf("GET onboarding?range=1y = %d %s, want 400", code, body)
	}
}

// TestEventsTakesSeveralKinds: a comma separated kind matches any of them,
// which is how the panel lists every admin action.
func TestEventsTakesSeveralKinds(t *testing.T) {
	e := newEnv(t, "999")
	e.makePlayer(t, "999", "the-admin", 0, 0)
	for _, kind := range []string{"admin.give_liens", "admin.other", "liens.change"} {
		e.seedEvent(t, &models.Event{At: time.Now(), Kind: kind, Source: "admin", PlayerID: "999"})
	}

	path := prefix + "/events?kind=admin.give_liens,admin.other"
	code, body := e.get(t, e.login(t, "999"), path)
	if code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, code, body)
	}
	var out struct {
		Items []struct {
			Kind string `json:"kind"`
		} `json:"items"`
	}
	dataOf(t, path, body, &out)
	if len(out.Items) != 2 {
		t.Errorf("%d events, want the 2 admin ones: %v", len(out.Items), out.Items)
	}
}

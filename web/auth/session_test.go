package auth

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/session"
)

func TestLogoutTarget(t *testing.T) {
	cases := map[string]string{
		"":                      "/market/",
		"/market/listings/":     "/market/listings/",
		"/":                     "/",
		"//evil.example":        "/market/",
		"/\\evil.example":       "/market/",
		"https://evil.example/": "/market/",
	}
	for to, want := range cases {
		if got := logoutTarget(to); got != want {
			t.Errorf("logoutTarget(%q) = %q, want %q", to, got, want)
		}
	}
}

type sessionEnv struct {
	db  *models.DB
	api humatest.TestAPI
	mux *http.ServeMux
}

func newSessionEnv(t *testing.T) *sessionEnv {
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

	_, tapi := humatest.New(t, huma.DefaultConfig("test", "1"))
	mux := http.NewServeMux()
	NewSessionHandler(&deps.Deps{DB: db}, tapi, mux)
	return &sessionEnv{db: db, api: tapi, mux: mux}
}

// loggedIn inserts a player and a live session for them.
func (e *sessionEnv) loggedIn(t *testing.T) (*models.Player, string) {
	t.Helper()
	id := strconv.FormatInt(time.Now().UnixNano(), 10)
	p := models.NewPlayer(id, "session-"+id)
	if err := e.db.Players.Insert(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = e.db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(context.Background())
	})
	sid, err := session.CreateSession(t.Context(), e.db, id)
	if err != nil {
		t.Fatal(err)
	}
	return p, sid
}

func (e *sessionEnv) me(t *testing.T, sid string) *MeView {
	t.Helper()
	var resp interface{ Result() *http.Response }
	if sid == "" {
		resp = e.api.Get("/apis/auth/me")
	} else {
		resp = e.api.Get("/apis/auth/me", "Cookie: session="+sid)
	}
	res := resp.Result()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /apis/auth/me = %d, want 200", res.StatusCode)
	}
	var body struct {
		Data MeOutput `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.Data.Player
}

// TestMe: the header learns who is logged in, and nobody is no error.
func TestMe(t *testing.T) {
	e := newSessionEnv(t)
	p, sid := e.loggedIn(t)

	if got := e.me(t, ""); got != nil {
		t.Fatalf("me without a cookie = %+v, want null", got)
	}
	if got := e.me(t, "no-such-session"); got != nil {
		t.Fatalf("me with an unknown session = %+v, want null", got)
	}
	got := e.me(t, sid)
	if got == nil || got.ID != p.ID || got.Name != p.Username {
		t.Fatalf("me = %+v, want %s %q", got, p.ID, p.Username)
	}
}

// TestLogout: the session row goes, the cookie is cleared, and the browser
// goes back where it came from.
func TestLogout(t *testing.T) {
	e := newSessionEnv(t)
	_, sid := e.loggedIn(t)

	req := httptest.NewRequest(http.MethodGet, "/auth/logout?to=/market/listings/", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: sid})
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("logout = %d, want 302", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/market/listings/" {
		t.Fatalf("logout Location = %q, want /market/listings/", loc)
	}
	cleared := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == "session" && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatal("logout did not clear the session cookie")
	}
	if got := e.me(t, sid); got != nil {
		t.Fatalf("me after logout = %+v, want null", got)
	}
}

package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/market"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

var (
	testServerOnce sync.Once
	sharedServer   *httptest.Server
	serverErr      error
)

// newTestServer builds the web app over an unreachable database and serves
// its mux. The server is built exactly once and shared by every test of the
// package; its pool lives until the process ends.
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	testServerOnce.Do(func() {
		sharedServer, serverErr = newSharedServer()
	})
	if serverErr != nil {
		t.Fatal(serverErr)
	}
	return sharedServer
}

func newSharedServer() (*httptest.Server, error) {
	pool, err := pgxpool.New(context.Background(), "postgres://nobody@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		return nil, err
	}

	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		pool.Close()
		return nil, err
	}

	config := &env.Config{}
	config.Discord.App.BaseURI = "http://localhost/auth/discord"
	config.Github.App.BaseURI = "http://localhost/auth/github"
	config.TopGg.WebhookSecret = "whs_secret"

	// The database is unreachable: every query fails.
	w := NewWebApp(WithDeps(testDeps(config, db)))

	return httptest.NewServer(w.Mux), nil
}

type envelope struct {
	Meta struct {
		Success bool `json:"success"`
	} `json:"meta"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code     string `json:"code"`
		Message  string `json:"message"`
		Redirect string `json:"redirect"`
	} `json:"error"`
}

func do(t *testing.T, srv *httptest.Server, method, path, body string) (*http.Response, []byte) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, b
}

func decode(t *testing.T, b []byte) envelope {
	t.Helper()

	var e envelope
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatalf("not an API response: %s", b)
	}
	return e
}

func TestRoutes(t *testing.T) {
	srv := newTestServer(t)

	t.Run("API errors use the response envelope", func(t *testing.T) {
		resp, b := do(t, srv, http.MethodGet, "/apis/market/latest/listings", "")
		e := decode(t, b)
		if resp.StatusCode != http.StatusInternalServerError || e.Meta.Success || e.Error == nil || e.Error.Code != "INTERNAL_SERVER_ERROR" {
			t.Fatalf("got %d %s", resp.StatusCode, b)
		}
		if got := resp.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content type is %q", got)
		}
	})

	t.Run("logged out players are sent to log in", func(t *testing.T) {
		resp, b := do(t, srv, http.MethodPost, "/apis/trades/1234", `{"offer":[],"receive":[]}`)
		e := decode(t, b)
		if resp.StatusCode != http.StatusUnauthorized || e.Error == nil || e.Error.Redirect != "/auth/discord/?playerId=1234&w=trades" {
			t.Fatalf("got %d %s", resp.StatusCode, b)
		}

		resp, b = do(t, srv, http.MethodGet, "/apis/trades/self/cards", "")
		e = decode(t, b)
		if resp.StatusCode != http.StatusUnauthorized || e.Error == nil || e.Error.Redirect != "/auth/discord/?w=trades" {
			t.Fatalf("got %d %s", resp.StatusCode, b)
		}
	})

	t.Run("top.gg needs a valid signature", func(t *testing.T) {
		body := `{"type":"webhook.test","data":{"user":{"platform_id":"2"}}}`
		for name, header := range map[string]string{
			"unsigned":     "",
			"wrong secret": topggSignature("whs_other", time.Now(), body),
			"stale":        topggSignature("whs_secret", time.Now().Add(-time.Hour), body),
		} {
			resp, b := doTopgg(t, srv, header, body)
			if resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("%s: got %d %s", name, resp.StatusCode, b)
			}
		}
	})

	t.Run("top.gg test event", func(t *testing.T) {
		body := `{"type":"webhook.test","data":{"user":{"platform_id":"2"}}}`
		resp, b := doTopgg(t, srv, topggSignature("whs_secret", time.Now(), body), body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("got %d %s", resp.StatusCode, b)
		}
	})

	t.Run("top.gg malformed vote", func(t *testing.T) {
		for _, body := range []string{`not json`, `{"type":"vote.create","data":{"user":{"platform_id":"x"}}}`} {
			resp, b := doTopgg(t, srv, topggSignature("whs_secret", time.Now(), body), body)
			e := decode(t, b)
			if resp.StatusCode != http.StatusBadRequest || e.Error == nil || e.Error.Code != "BAD_REQUEST" {
				t.Errorf("%q: got %d %s", body, resp.StatusCode, b)
			}
		}
	})

	t.Run("pages and files", func(t *testing.T) {
		for _, tc := range []struct {
			path   string
			status int
			header string
			value  string
		}{
			{"/auth/discord", http.StatusFound, "Location", "/auth/discord/"},
			{"/auth/github", http.StatusFound, "Location", "/auth/github/"},
			{"/auth/discord/?w=nowhere", http.StatusFound, "Location", "/landing/error/?error=403"},
			{"/invite", http.StatusTemporaryRedirect, "Location", "/"},
			{"/", http.StatusOK, "", ""},
			{"/cdn/cards/ruby/", http.StatusOK, "Cache-Control", "public, max-age=3600"},
			{"/apis/metrics/", http.StatusNotFound, "", ""},
			{"/apis/stats/sse", http.StatusServiceUnavailable, "", ""},
			{"/apis/openapi.json", http.StatusOK, "", ""},
			{"/apis/docs", http.StatusOK, "", ""},
		} {
			resp, b := do(t, srv, http.MethodGet, tc.path, "")
			if resp.StatusCode != tc.status {
				t.Errorf("%s: got %d %.200s", tc.path, resp.StatusCode, b)
			}
			if tc.header != "" && resp.Header.Get(tc.header) != tc.value {
				t.Errorf("%s: %s is %q", tc.path, tc.header, resp.Header.Get(tc.header))
			}
		}
	})
}

// TestRootRedirectsDiscordFrame sends the Activity, which Discord opens at /
// with a frame_id in the query, to the /activity/ page with the query kept.
// Anything else stays the landing page.
func TestRootRedirectsDiscordFrame(t *testing.T) {
	srv := newTestServer(t)

	resp, b := do(t, srv, http.MethodGet, "/?frame_id=abc&instance_id=i", "")
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("got %d %s", resp.StatusCode, b)
	}
	if loc := resp.Header.Get("Location"); loc != "/activity/?frame_id=abc&instance_id=i" {
		t.Fatalf("Location %q, want /activity/?frame_id=abc&instance_id=i", loc)
	}

	resp, b = do(t, srv, http.MethodGet, "/", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, b)
	}
}

func topggSignature(secret string, at time.Time, body string) string {
	ts := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + body))
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func doTopgg(t *testing.T, srv *httptest.Server, signature, body string) (*http.Response, []byte) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/topgg/webhook", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if signature != "" {
		req.Header.Set("x-topgg-signature", signature)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, b
}

// testDeps is the web app's deps over db: the event bus and the market
// service the app builds, without Discord or jobs.
func testDeps(config *env.Config, db *models.DB) *deps.Deps {
	bus := events.New()
	return &deps.Deps{
		Rand:   lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)),
		Config: config,
		Events: bus,
		DB:     db,
		Market: market.New(market.Deps{DB: db, Events: bus, Config: config}),
	}
}

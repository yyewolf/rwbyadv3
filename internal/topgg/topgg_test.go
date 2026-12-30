package topgg

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"

	"github.com/yyewolf/rwbyadv3/internal/env"
)

func TestNewReportsOnlyInProd(t *testing.T) {
	cases := []struct {
		mode  env.Mode
		token string
		want  bool
	}{
		{env.Prod, "token", true},
		{env.Prod, "", false},
		{env.Preprod, "token", false},
		{env.Dev, "token", false},
		{env.Unset, "token", false},
	}
	for _, c := range cases {
		cfg := &env.Config{Mode: c.mode}
		cfg.TopGg.Token = c.token
		if got := New(cfg) != nil; got != c.want {
			t.Errorf("mode %q with token %q: reports = %v, want %v", c.mode, c.token, got, c.want)
		}
	}
}

// fakeAPI answers every request with status and keeps the last one.
type fakeAPI struct {
	status int
	req    *http.Request
	body   string
	// resent is the body GetBody returns, which a retry sends.
	resent string
}

func (f *fakeAPI) RoundTrip(req *http.Request) (*http.Response, error) {
	f.req = req
	b, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	f.body = strings.TrimSpace(string(b))

	again, err := req.GetBody()
	if err != nil {
		return nil, err
	}
	if b, err = io.ReadAll(again); err != nil {
		return nil, err
	}
	f.resent = strings.TrimSpace(string(b))

	return &http.Response{StatusCode: f.status, Body: http.NoBody, Request: req}, nil
}

func (f *fakeAPI) check(t *testing.T, method, path, body string) {
	t.Helper()
	if f.req.Method != method || f.req.URL.String() != "https://top.gg/api"+path {
		t.Errorf("request = %s %s, want %s %s", f.req.Method, f.req.URL, method, path)
	}
	if got := f.req.Header.Get("Authorization"); got != "Bearer token" {
		t.Errorf("Authorization = %q", got)
	}
	if f.body != body || f.resent != body {
		t.Errorf("body = %s, on a retry %s, want %s", f.body, f.resent, body)
	}
}

func TestPostMetricsSendsOnlyBotFields(t *testing.T) {
	api := &fakeAPI{status: http.StatusNoContent}
	if err := newClient("token", api).PostMetrics(context.Background(), 420, 1); err != nil {
		t.Fatal(err)
	}
	api.check(t, http.MethodPatch, "/v1/projects/@me/metrics", `{"server_count":420,"shard_count":1}`)
	if api.req.ContentLength != int64(len(api.body)) {
		t.Errorf("Content-Length = %d, want %d", api.req.ContentLength, len(api.body))
	}
}

func TestPostCommands(t *testing.T) {
	api := &fakeAPI{status: http.StatusNoContent}
	c := newClient("token", api)

	cmds := []discord.SlashCommandCreate{{Name: "daily", Description: "Claim it"}}
	if err := c.PostCommands(context.Background(), cmds); err != nil {
		t.Fatal(err)
	}
	api.check(t, http.MethodPut, "/v1/projects/@me/commands", `[{"type":1,"name":"daily","description":"Claim it"}]`)

	if err := c.PostCommands(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	api.check(t, http.MethodPut, "/v1/projects/@me/commands", `[]`)
}

func guilds() cache.GuildCache {
	return cache.New(cache.WithCaches(cache.FlagGuilds))
}

func TestServerCountIncludesServersNotLoaded(t *testing.T) {
	g := guilds()
	for _, id := range []snowflake.ID{1, 2} {
		g.AddGuild(discord.CacheGuild{Guild: discord.Guild{ID: id}})
	}
	// 2 is loaded and announced again, as after a reconnect.
	g.SetGuildUnready(2, true)
	g.SetGuildUnready(3, true)
	g.SetGuildUnavailable(4, true)

	if got := serverCount(g); got != 4 {
		t.Errorf("serverCount = %d, want 4", got)
	}
}

func TestMetricsWorkerRetriesAllButABadToken(t *testing.T) {
	for status, cancels := range map[int]bool{
		http.StatusUnauthorized:        true,
		http.StatusUnprocessableEntity: false,
	} {
		w := &MetricsWorker{Client: newClient("token", &fakeAPI{status: status}), Guilds: guilds()}
		err := w.Work(context.Background(), &river.Job[MetricsArgs]{})
		if err == nil {
			t.Fatalf("status %d: want an error", status)
		}
		var cancel *river.JobCancelError
		if got := errors.As(err, &cancel); got != cancels {
			t.Errorf("status %d: cancels = %v, want %v", status, got, cancels)
		}
	}
}

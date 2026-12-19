package web

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// newStreamsTestApp builds a web app like the shared test server does, but
// hands the app itself back, so a test can drive its streams context.
func newStreamsTestApp(t *testing.T) *WebApp {
	t.Helper()

	pool, err := pgxpool.New(t.Context(), "postgres://nobody@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	config := &env.Config{}
	config.Discord.App.BaseURI = "http://localhost/auth/discord"
	config.Github.App.BaseURI = "http://localhost/auth/github"

	return NewWebApp(WithDeps(&deps.Deps{Config: config, Events: events.New(), DB: db}))
}

// TestWithStreamsEndsWithClientAndStop: a stream's context follows the
// request's own cancellation, so a client that left ends its stream, and it
// also ends when the app cancels its streams context on Stop.
func TestWithStreamsEndsWithClientAndStop(t *testing.T) {
	w := newStreamsTestApp(t)

	// A probe route the withStreams middleware treats as a stream: it
	// signals entry and ends only when its request context does.
	entered := make(chan struct{}, 2)
	ended := make(chan struct{}, 2)
	w.Mux.HandleFunc("GET /apis/test/sse", func(rw http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-r.Context().Done()
		ended <- struct{}{}
	})

	srv := httptest.NewServer(w.withStreams(w.Mux))
	t.Cleanup(srv.Close)

	do := func(ctx context.Context) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/apis/test/sse", nil)
		if err != nil {
			t.Error(err)
			return
		}
		go func() {
			resp, err := http.DefaultClient.Do(req)
			if resp != nil {
				resp.Body.Close()
			}
			_ = err // a cancelled request answers with an error
		}()
	}

	// Nothing has happened: the stream is still open.
	do(t.Context())
	<-entered
	select {
	case <-ended:
		t.Fatal("the stream ended before anything happened")
	case <-time.After(50 * time.Millisecond):
	}

	// The client leaves: its request context must end the stream.
	ctx, cancel := context.WithCancel(t.Context())
	do(ctx)
	<-entered
	cancel()
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Fatal("cancelling the client did not end the stream")
	}

	// The app cancels its streams context, as Stop does: the stream ends.
	do(t.Context())
	<-entered
	select {
	case <-ended:
		t.Fatal("the stream ended before Stop")
	case <-time.After(50 * time.Millisecond):
	}
	w.stopStreams()
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Fatal("cancelling the streams context did not end the stream")
	}
}

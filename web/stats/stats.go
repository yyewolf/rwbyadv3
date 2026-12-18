// Package stats serves the public stats stream: the pull wall and its
// numbers as server-sent events on GET /apis/stats/sse. No login: the page
// is public, and nothing on it says who pulled.
package stats

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/pulls"
	"github.com/yyewolf/rwbyadv3/web/sse"
)

// pingEvery is how often a quiet stream sends its keep-alive comment.
const pingEvery = 25 * time.Second

// writeTimeout bounds each write: a client that stops reading must not
// hold the stream's goroutine for the shutdown grace period.
const writeTimeout = 10 * time.Second

// feed is what the stream needs from the pull feed.
type feed interface {
	Subscribe() (pulls.Update, <-chan pulls.Message, func(), error)
}

// NewHandler mounts the stream on the mux.
func NewHandler(deps *deps.Deps, mux *http.ServeMux) {
	mux.Handle("GET /apis/stats/sse", streamHandler(feedFrom(deps), pingEvery))
}

// feedFrom narrows the deps to the interface, or nil when there is no feed
// to stream from.
func feedFrom(deps *deps.Deps) feed {
	if deps == nil || deps.Pulls == nil {
		return nil
	}
	return deps.Pulls
}

// streamHandler is the stream itself. One goroutine only writes to the
// response, this one: it selects over the subscriber's channel, the ping
// ticker and the request's context, and returns when any of them ends the
// stream.
func streamHandler(f feed, pingEvery time.Duration) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		if f == nil {
			http.Error(rw, "stats feed unavailable", http.StatusServiceUnavailable)
			return
		}

		snapshot, ch, cancel, err := f.Subscribe()
		if err != nil {
			// Full or stopped: the page reconnects and retries.
			http.Error(rw, "stats feed unavailable", http.StatusServiceUnavailable)
			return
		}
		defer cancel()

		rw.Header().Set("Content-Type", "text/event-stream")
		rw.Header().Set("Cache-Control", "no-cache")
		rw.Header().Set("X-Accel-Buffering", "no")

		rc := http.NewResponseController(rw)

		// write sends one framed event. An error of any kind ends the
		// stream; the client reconnects and gets a fresh snapshot.
		write := func(ev *sse.Event) bool {
			// A writer that cannot take a deadline could wedge forever on a
			// stuck client, so it ends the stream like any other error.
			if err := rc.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
				return false
			}
			if err := ev.MarshalTo(rw); err != nil {
				return false
			}
			rc.Flush()
			return true
		}

		send := func(kind pulls.Kind, upd pulls.Update) bool {
			b, err := json.Marshal(upd)
			if err != nil {
				return false
			}
			return write(&sse.Event{Data: b, Event: []byte(kind)})
		}

		if !send(pulls.KindSnapshot, snapshot) {
			return
		}

		ticker := time.NewTicker(pingEvery)
		defer ticker.Stop()

		for {
			select {
			case m, ok := <-ch:
				if !ok {
					// The feed dropped this subscriber or stopped.
					return
				}
				if !send(m.Kind, m.Update) {
					return
				}
			case <-ticker.C:
				if !write(&sse.Event{Comment: []byte("ping")}) {
					return
				}
			case <-r.Context().Done():
				return
			}
		}
	}
}

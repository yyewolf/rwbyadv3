package stats

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/pulls"
)

// fakeFeed stands in for the pull feed: a canned snapshot, a channel the
// test pushes messages into, and a cancel func it can watch.
type fakeFeed struct {
	snapshot pulls.Update
	subErr   error
	olderErr error

	mu       atomic.Bool
	ch       chan pulls.Message
	canceled atomic.Bool
}

func (f *fakeFeed) Subscribe() (pulls.Update, <-chan pulls.Message, func(), error) {
	if f.subErr != nil {
		return pulls.Update{}, nil, nil, f.subErr
	}
	f.ch = make(chan pulls.Message, 4)
	f.canceled.Store(false)
	return f.snapshot, f.ch, func() {
		f.canceled.Store(true)
		close(f.ch)
	}, nil
}

func (f *fakeFeed) Older(_ context.Context, before string) (pulls.Page, error) {
	if before != "k7" {
		return pulls.Page{}, pulls.ErrUnknownKey
	}
	if f.olderErr != nil {
		return pulls.Page{}, f.olderErr
	}
	return pulls.Page{Pulls: []pulls.Pull{{Key: "k6", CardType: "ruby"}}, More: true}, nil
}

// TestOlderPages: the page after a pull comes back as JSON, an unknown pull
// is a 404, and a failed read or a missing feed is a 503.
func TestOlderPages(t *testing.T) {
	get := func(f feed, query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		olderHandler(f)(rec, httptest.NewRequest(http.MethodGet, "/apis/stats/pulls"+query, nil))
		return rec
	}

	rec := get(&fakeFeed{}, "?before=k7")
	var page pulls.Page
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	if rec.Code != http.StatusOK || !page.More || len(page.Pulls) != 1 || page.Pulls[0].Key != "k6" {
		t.Errorf("got %d %+v, want the page after k7", rec.Code, page)
	}
	for _, query := range []string{"", "?before=nope"} {
		if rec := get(&fakeFeed{}, query); rec.Code != http.StatusNotFound {
			t.Errorf("query %q: got %d, want 404", query, rec.Code)
		}
	}
	if rec := get(&fakeFeed{olderErr: errors.New("down")}, "?before=k7"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("failed read: got %d, want 503", rec.Code)
	}
	if rec := get(nil, "?before=k7"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("no feed: got %d, want 503", rec.Code)
	}
}

// readEvent reads one SSE event, skipping comment lines. It fails the test
// rather than blocking forever on a stream that stopped.
func readEvent(t *testing.T, r io.Reader) (name string, data string) {
	t.Helper()

	type result struct {
		name string
		data string
	}
	done := make(chan result, 1)
	go func() {
		br := bufio.NewReader(r)
		var ev, data string
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				done <- result{}
				return
			}
			line = strings.TrimRight(line, "\r\n")
			switch {
			case line == "":
				if ev != "" || data != "" {
					done <- result{ev, data}
					return
				}
			case strings.HasPrefix(line, ":"):
			case strings.HasPrefix(line, "event: "):
				ev = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				data = strings.TrimPrefix(line, "data: ")
			}
		}
	}()

	select {
	case r := <-done:
		return r.name, r.data
	case <-time.After(3 * time.Second):
		t.Fatal("timed out reading an event")
		return "", ""
	}
}

// TestStreamSnapshotThenPulls: the stream opens with the snapshot, then
// carries releases, with the SSE framing and headers, and the subscriber is
// released when the client disconnects.
func TestStreamSnapshotThenPulls(t *testing.T) {
	at := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	ff := &fakeFeed{snapshot: pulls.Update{
		Pulls: []pulls.Pull{{Key: "k7", CardType: "ruby", Name: "Ruby Rose", Rarity: 4, IV: 92.31, At: at}},
		Stats: pulls.Stats{Today: 1, Week: 1},
	}}

	srv := httptest.NewServer(streamHandler(ff, time.Hour))
	defer srv.Close()

	ctx, cancelReq := context.WithCancel(t.Context())
	defer cancelReq()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	for header, want := range map[string]string{
		"Content-Type":      "text/event-stream",
		"Cache-Control":     "no-cache",
		"X-Accel-Buffering": "no",
	} {
		if got := resp.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}

	name, data := readEvent(t, resp.Body)
	if name != "snapshot" {
		t.Fatalf("first event %q, want snapshot", name)
	}
	if !strings.Contains(data, `"cardType":"ruby"`) || !strings.Contains(data, `"today":1`) {
		t.Errorf("snapshot data %q", data)
	}

	ff.ch <- pulls.Message{Kind: pulls.KindPulls, Update: pulls.Update{
		Pulls: []pulls.Pull{{Key: "k8", CardType: "weiss", Name: "Weiss Schnee", Rarity: 3, IV: 50}},
		Stats: pulls.Stats{Today: 2, Week: 2},
	}}
	name, data = readEvent(t, resp.Body)
	if name != "pulls" {
		t.Fatalf("second event %q, want pulls", name)
	}
	if !strings.Contains(data, `"key":"k8"`) || !strings.Contains(data, `"today":2`) {
		t.Errorf("pulls data %q", data)
	}

	// The client leaves: the handler must release its subscriber.
	cancelReq()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !ff.canceled.Load() {
		time.Sleep(5 * time.Millisecond)
	}
	if !ff.canceled.Load() {
		t.Fatal("the subscriber was not released when the client left")
	}
}

// TestStreamPings: a quiet stream still sends the : ping comment.
func TestStreamPings(t *testing.T) {
	ff := &fakeFeed{snapshot: pulls.Update{Pulls: []pulls.Pull{}}}

	srv := httptest.NewServer(streamHandler(ff, 30*time.Millisecond))
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	name, _ := readEvent(t, resp.Body)
	if name != "snapshot" {
		t.Fatalf("first event %q, want snapshot", name)
	}

	// Read lines until the ping comment lands; the reader above skips
	// comments, so this one reads raw.
	done := make(chan bool, 1)
	go func() {
		br := bufio.NewReader(resp.Body)
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				done <- false
				return
			}
			if strings.TrimRight(line, "\r\n") == ": ping" {
				done <- true
				return
			}
		}
	}()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("the stream ended before a ping")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no ping arrived")
	}
}

// TestStreamUnavailable: a nil feed, and a feed that refuses the
// subscriber, both answer 503 before anything is written.
func TestStreamUnavailable(t *testing.T) {
	t.Run("nil feed", func(t *testing.T) {
		srv := httptest.NewServer(streamHandler(nil, time.Hour))
		defer srv.Close()

		resp, err := http.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("status %d, want 503", resp.StatusCode)
		}
	})

	t.Run("full feed", func(t *testing.T) {
		ff := &fakeFeed{subErr: pulls.ErrFull}
		srv := httptest.NewServer(streamHandler(ff, time.Hour))
		defer srv.Close()

		resp, err := http.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("status %d, want 503", resp.StatusCode)
		}
	})
}

// failingWriter fails every write, like a client that died mid-stream.
type failingWriter struct {
	http.ResponseWriter
}

func (w *failingWriter) Write([]byte) (int, error) { return 0, errors.New("the client is gone") }
func (w *failingWriter) Flush()                    {}
func (w *failingWriter) SetWriteDeadline(time.Time) error {
	return nil
}

// deadlineFailWriter accepts writes but cannot take a write deadline, like
// a response writer that does not support them.
type deadlineFailWriter struct {
	http.ResponseWriter
}

func (w *deadlineFailWriter) SetWriteDeadline(time.Time) error {
	return errors.New("deadlines are not supported")
}
func (w *deadlineFailWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *deadlineFailWriter) Flush()                      {}

// TestStreamReturnsWithoutDeadline: a writer that cannot take a write
// deadline ends the stream instead of risking an unbounded wait on a stuck
// client.
func TestStreamReturnsWithoutDeadline(t *testing.T) {
	ff := &fakeFeed{snapshot: pulls.Update{Pulls: []pulls.Pull{}}}

	done := make(chan struct{})
	go func() {
		rw := &deadlineFailWriter{ResponseWriter: httptest.NewRecorder()}
		streamHandler(ff, time.Hour).ServeHTTP(rw, httptest.NewRequest(http.MethodGet, "/", nil))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the handler kept going after the write deadline failed")
	}
}

// TestStreamReturnsOnWriteError: a response writer that fails ends the
// handler instead of retrying.
func TestStreamReturnsOnWriteError(t *testing.T) {
	ff := &fakeFeed{snapshot: pulls.Update{Pulls: []pulls.Pull{}}}

	done := make(chan struct{})
	go func() {
		rw := &failingWriter{ResponseWriter: httptest.NewRecorder()}
		streamHandler(ff, time.Hour).ServeHTTP(rw, httptest.NewRequest(http.MethodGet, "/", nil))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the handler kept going after a write error")
	}
}

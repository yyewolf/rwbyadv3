package pulls

import (
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"
)

// TestKeyer: a key reads back to its card, never shows the id, stays the
// same for one secret and differs for another.
func TestKeyer(t *testing.T) {
	id := uuid.New()
	k := newKeyer("secret")

	key := k.of(id)
	if back, ok := k.cardID(key); !ok || back != id {
		t.Errorf("key reads back to %v, want %v", back, id)
	}
	if strings.Contains(key, strings.ReplaceAll(id.String(), "-", "")) {
		t.Errorf("key %s shows the card id %s", key, id)
	}
	if again := newKeyer("secret").of(id); again != key {
		t.Errorf("the same secret gives %s, then %s", key, again)
	}
	if newKeyer("other").of(id) == key || newKeyer("").of(id) == newKeyer("").of(id) {
		t.Error("two ciphers give one key")
	}
	if k.of(uuid.Nil()) == k.of(uuid.Nil()) {
		t.Error("two pulls with no card id share a key")
	}
	for _, bad := range []string{"", "zz", key[:30], key + "00"} {
		if _, ok := k.cardID(bad); ok {
			t.Errorf("%q was read as a key", bad)
		}
	}
}

// TestOlderPages walks from the wall to the first pull: every pull shows up
// once, newest first, even when a whole page shares one time. Public times
// are cut to the minute, and a restart with the same secret keeps the keys.
func TestOlderPages(t *testing.T) {
	useTestLibrary(t)
	db := testDB(t)
	ctx := t.Context()
	clock := &fakeClock{t: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)}

	const total = 100
	for i := range total {
		// Thirty in a row share each time.
		at := time.Date(2026, 12, 17, 8, i/30, 7, 0, time.UTC)
		seedPull(t, ctx, db, at, map[string]any{"type": "test-ruby", "rarity": 1, "iv": i})
	}

	f := NewFeed(db, WithClock(clock.Now), WithSecret("s"))
	defer f.Stop()
	if err := f.Load(ctx); err != nil {
		t.Fatal(err)
	}
	snap, _, cancel, err := f.Subscribe()
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()

	// The pages are read by a second feed, like after a restart.
	g := NewFeed(db, WithClock(clock.Now), WithSecret("s"))
	defer g.Stop()

	all := snap.Pulls
	for pages := 0; ; pages++ {
		if pages > total {
			t.Fatal("the pages never end")
		}
		page, err := g.Older(ctx, all[len(all)-1].Key)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, page.Pulls...)
		if !page.More {
			break
		}
		if len(page.Pulls) != OlderPage {
			t.Fatalf("a page with more after it holds %d pulls", len(page.Pulls))
		}
	}

	if len(all) != total {
		t.Fatalf("read %d pulls, want %d", len(all), total)
	}
	seen := map[string]bool{}
	for i, p := range all {
		if seen[p.Key] {
			t.Errorf("pull %d shows up twice", i)
		}
		seen[p.Key] = true
		if i > 0 && p.At.After(all[i-1].At) {
			t.Errorf("pull %d is newer than the one before it", i)
		}
		if p.At != p.At.Truncate(time.Minute) {
			t.Errorf("pull %d has the exact time %v", i, p.At)
		}
	}

	last, err := g.Older(ctx, all[total-1].Key)
	if err != nil || len(last.Pulls) != 0 || last.Pulls == nil || last.More {
		t.Errorf("after the first pull: %+v, %v, want an empty page", last, err)
	}
}

// TestOlderHoldsBackUnreleased: a pull that may still wait for its release
// is not readable through the pages, and a key of no pull is refused.
func TestOlderHoldsBackUnreleased(t *testing.T) {
	useTestLibrary(t)
	db := testDB(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	clock := &fakeClock{t: now}

	for _, ago := range []time.Duration{time.Minute, 15 * time.Second, 5 * time.Second} {
		seedPull(t, ctx, db, now.Add(-ago), map[string]any{"type": "test-ruby", "iv": ago.Seconds()})
	}
	f := NewFeed(db, WithClock(clock.Now))
	defer f.Stop()
	if err := f.Load(ctx); err != nil {
		t.Fatal(err)
	}
	snap, _, cancel, err := f.Subscribe()
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()

	page, err := f.Older(ctx, snap.Pulls[0].Key)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Pulls) != 1 || page.Pulls[0].IV != 60 {
		t.Errorf("got %+v, want only the pull from a minute ago", page.Pulls)
	}

	for _, key := range []string{"", "nope", f.keys.of(uuid.New())} {
		if _, err := f.Older(ctx, key); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("key %q: got %v, want ErrUnknownKey", key, err)
		}
	}
}

package pulls

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// fakeClock is a clock the test moves by hand. The feed's goroutines read it
// under the same lock the test writes through, so -race stays quiet.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// useTestLibrary points the card library at a hand-built one for the test.
func useTestLibrary(t *testing.T) {
	t.Helper()
	old := cards.Cards
	cards.Cards = map[string]*cards.Card{
		"test-ruby":  {ID: "test-ruby", Name: "Ruby Rose", Type: cards.CardTypeCharacter},
		"test-weiss": {ID: "test-weiss", Name: "Weiss Schnee", Type: cards.CardTypeCharacter},
		"beowolf":    {ID: "beowolf", Name: "Beowolf", Type: cards.CardTypeGrimm},
	}
	t.Cleanup(func() { cards.Cards = old })
}

func constantDelay(d time.Duration) func() time.Duration {
	return func() time.Duration { return d }
}

// staggeredDelay hands out growing delays, so releases run in publish
// order: equal delays would fire together, in arbitrary order.
func staggeredDelay(step time.Duration) func() time.Duration {
	n := 0
	return func() time.Duration {
		n++
		return time.Duration(n) * step
	}
}

func baseClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 12, 18, 11, 0, 0, 250_000_000, time.FixedZone("CET", 3600))}
}

// TestPublishReleasesWholeOpenAfterDelay: the open returns at once, lands on
// subscribers as one message after the delay, in opening order, with the
// name, grimm flag and stats filled from the card library.
func TestPublishReleasesWholeOpenAfterDelay(t *testing.T) {
	useTestLibrary(t)
	clock := baseClock()

	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(nil, WithClock(clock.Now), WithDelay(constantDelay(10*time.Second)))
		defer f.Stop()

		snap, ch, cancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer cancel()
		if len(snap.Pulls) != 0 {
			t.Fatalf("first snapshot holds %d pulls, want none", len(snap.Pulls))
		}

		f.Publish([]*models.Card{
			{CardType: "test-ruby", Rarity: 4, IndividualValue: 92.31},
			{CardType: "beowolf", Rarity: 2, IndividualValue: 40},
		})

		select {
		case m := <-ch:
			t.Fatalf("released before the delay: %+v", m)
		default:
		}

		m := <-ch
		if m.Kind != KindPulls {
			t.Fatalf("message kind %q, want %q", m.Kind, KindPulls)
		}
		if len(m.Pulls) != 2 {
			t.Fatalf("%d pulls in the message, want the whole open", len(m.Pulls))
		}
		if m.Pulls[0].CardType != "test-ruby" || m.Pulls[1].CardType != "beowolf" {
			t.Fatalf("pulls out of opening order: %+v", m.Pulls)
		}
		if m.Pulls[0].Key == "" || m.Pulls[0].Key == m.Pulls[1].Key {
			t.Fatalf("keys %q and %q, want two different ones", m.Pulls[0].Key, m.Pulls[1].Key)
		}
		if m.Pulls[0].Name != "Ruby Rose" {
			t.Errorf("name %q, want the library's", m.Pulls[0].Name)
		}
		if !m.Pulls[1].Grimm {
			t.Errorf("beowolf is a Grimm card")
		}
		if want := clock.Now().UTC().Truncate(time.Second); m.Pulls[0].At != want {
			t.Errorf("at %v, want the release time in UTC, to the second (%v)", m.Pulls[0].At, want)
		}
		if m.Stats.Today != 2 || m.Stats.Week != 2 {
			t.Errorf("today %d week %d, want 2 and 2", m.Stats.Today, m.Stats.Week)
		}
		if m.Stats.ByRarity != [6]int{0, 0, 1, 0, 1, 0} {
			t.Errorf("byRarity = %v", m.Stats.ByRarity)
		}
		if m.Stats.BestToday == nil || m.Stats.BestToday.CardType != "test-ruby" || m.Stats.BestToday.IV != 92.31 {
			t.Errorf("bestToday = %+v, want the ruby", m.Stats.BestToday)
		}
		if m.Stats.LastCollector != nil {
			t.Errorf("lastCollector = %+v, want none", m.Stats.LastCollector)
		}
	})
}

// TestUnknownTypeFallsBackToID: a card type the library does not know is
// named by its id, and is not a Grimm.
func TestUnknownTypeFallsBackToID(t *testing.T) {
	useTestLibrary(t)
	clock := baseClock()

	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(nil, WithClock(clock.Now), WithDelay(constantDelay(time.Second)))
		defer f.Stop()

		_, ch, cancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer cancel()

		f.Publish([]*models.Card{{CardType: "no-such-type", Rarity: 1}})
		m := <-ch
		if m.Pulls[0].Name != "no-such-type" || m.Pulls[0].Grimm {
			t.Errorf("pull = %+v, want the id as the name and no Grimm", m.Pulls[0])
		}
	})
}

// TestSnapshotDoesNotAlias: a snapshot taken before later releases keeps its
// own pulls and stats when the feed moves on.
func TestSnapshotDoesNotAlias(t *testing.T) {
	useTestLibrary(t)
	clock := baseClock()

	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(nil, WithClock(clock.Now), WithDelay(constantDelay(10*time.Second)))
		defer f.Stop()

		_, ch, cancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer cancel()

		f.Publish([]*models.Card{{CardType: "test-ruby", Rarity: 4, IndividualValue: 92.31}})
		if m := <-ch; len(m.Pulls) != 1 {
			t.Fatalf("first release: %+v", m)
		}
		f.Publish([]*models.Card{{CardType: "test-weiss", Rarity: 3, IndividualValue: 50}})
		if m := <-ch; len(m.Pulls) != 1 {
			t.Fatalf("second release: %+v", m)
		}

		snap, _, cancel2, err := f.Subscribe()
		if err != nil {
			t.Fatalf("second Subscribe: %v", err)
		}
		defer cancel2()
		if len(snap.Pulls) != 2 || snap.Pulls[0].CardType != "test-weiss" || snap.Pulls[1].CardType != "test-ruby" {
			t.Fatalf("snapshot pulls = %+v, want newest first", snap.Pulls)
		}
		if snap.Stats.BestToday == nil || snap.Stats.BestToday.CardType != "test-ruby" {
			t.Fatalf("snapshot bestToday = %+v, want the ruby", snap.Stats.BestToday)
		}

		// A better pull lands after the snapshot: the snapshot must not move.
		f.Publish([]*models.Card{{CardType: "test-weiss", Rarity: 3, IndividualValue: 99}})
		m := <-ch
		if m.Stats.BestToday == nil || m.Stats.BestToday.IV != 99 {
			t.Fatalf("new bestToday = %+v, want the weiss", m.Stats.BestToday)
		}
		if len(snap.Pulls) != 2 {
			t.Fatalf("the snapshot grew to %d pulls", len(snap.Pulls))
		}
		if snap.Stats.BestToday == nil || snap.Stats.BestToday.IV != 92.31 {
			t.Fatalf("the snapshot's bestToday moved to %+v", snap.Stats.BestToday)
		}
	})
}

// TestLatestKeptAt24: the wall holds the latest 24 pulls, newest first, and
// older ones fall off.
func TestLatestKeptAt24(t *testing.T) {
	useTestLibrary(t)
	clock := baseClock()

	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(nil, WithClock(clock.Now), WithDelay(staggeredDelay(time.Millisecond)))
		defer f.Stop()

		_, ch, cancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer cancel()

		for i := 0; i < 26; i++ {
			f.Publish([]*models.Card{{CardType: "test-ruby", Rarity: 0, IndividualValue: float64(i)}})
		}
		for i := 0; i < 26; i++ {
			<-ch
		}

		snap, _, _, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		if len(snap.Pulls) != 24 {
			t.Fatalf("%d pulls kept, want 24", len(snap.Pulls))
		}
		// Newest first: the last publish (iv 25) leads, keys run 3..26.
		if snap.Pulls[0].IV != 25 {
			t.Errorf("newest pull = %+v, want iv 25 key 26", snap.Pulls[0])
		}
		if snap.Pulls[23].IV != 2 {
			t.Errorf("oldest kept pull = %+v, want iv 2 key 3", snap.Pulls[23])
		}
		if snap.Stats.Today != 26 || snap.Stats.Week != 26 {
			t.Errorf("today %d week %d, want 26", snap.Stats.Today, snap.Stats.Week)
		}
		if snap.Stats.BestToday == nil || snap.Stats.BestToday.IV != 25 {
			t.Errorf("bestToday = %+v, want iv 25", snap.Stats.BestToday)
		}
	})
}

// TestSlowSubscriberDropped: a subscriber that stops reading is dropped when
// its buffer fills, its channel closes, and the others still get everything.
// Cancelling after the drop, and twice, is safe.
func TestSlowSubscriberDropped(t *testing.T) {
	useTestLibrary(t)
	clock := baseClock()

	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(nil, WithClock(clock.Now), WithDelay(constantDelay(time.Millisecond)))
		defer f.Stop()

		_, slowCh, slowCancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe slow: %v", err)
		}
		_, fastCh, fastCancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe fast: %v", err)
		}
		defer fastCancel()

		got := make([]Message, 0, SubscriberBuffer+2)
		// The fast reader signals when every release has landed, so the
		// test can wait without touching the slow subscriber's channel.
		allReceived := make(chan struct{})
		fastDone := make(chan struct{})
		go func() {
			for m := range fastCh {
				got = append(got, m)
				if len(got) == SubscriberBuffer+1 {
					close(allReceived)
				}
			}
			close(fastDone)
		}()

		for i := 0; i < SubscriberBuffer+1; i++ {
			f.Publish([]*models.Card{{CardType: "test-ruby", Rarity: 0, IndividualValue: float64(i)}})
		}

		<-allReceived

		// The slow subscriber's channel closed on the drop, after the
		// buffered messages.
		if _, ok := <-slowCh; !ok {
			t.Fatal("the slow subscriber lost messages before the drop")
		}
		drained := 1
		for {
			if _, ok := <-slowCh; ok {
				drained++
				continue
			}
			break
		}
		if drained != SubscriberBuffer {
			t.Fatalf("the dropped subscriber had delivered %d buffered messages, want %d", drained, SubscriberBuffer)
		}

		synctest.Wait()
		if len(got) != SubscriberBuffer+1 {
			t.Fatalf("the fast subscriber got %d messages, want all %d", len(got), SubscriberBuffer+1)
		}

		// Cancel after the drop, twice: both are no-ops.
		slowCancel()
		slowCancel()

		// A live cancel closes its channel.
		fastCancel()
		<-fastDone
	})
}

// TestSubscriberCap: the feed takes MaxSubscribers subscribers and refuses
// the next one; a freed slot is reusable.
func TestSubscriberCap(t *testing.T) {
	f := NewFeed(nil, WithClock(baseClock().Now), WithDelay(constantDelay(time.Second)))
	defer f.Stop()

	cancels := make([]func(), 0, MaxSubscribers)
	for i := 0; i < MaxSubscribers; i++ {
		_, _, cancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("subscriber %d: %v", i+1, err)
		}
		cancels = append(cancels, cancel)
	}
	if _, _, _, err := f.Subscribe(); err == nil {
		t.Fatal("the subscriber past the cap was accepted")
	}
	for _, cancel := range cancels {
		cancel()
	}
	if _, _, _, err := f.Subscribe(); err != nil {
		t.Errorf("a freed slot was not reusable: %v", err)
	}
}

// TestCancelTwice: the second cancel is a no-op, and the feed goes on.
func TestCancelTwice(t *testing.T) {
	f := NewFeed(nil, WithClock(baseClock().Now), WithDelay(constantDelay(time.Second)))
	defer f.Stop()

	_, ch, cancel, err := f.Subscribe()
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	cancel()
	if _, ok := <-ch; ok {
		t.Error("the channel stayed open after the cancel")
	}
	cancel()
	if _, _, _, err := f.Subscribe(); err != nil {
		t.Errorf("the feed stopped taking subscribers after a cancel: %v", err)
	}
}

// TestStopClosesAndRejects: Stop closes every subscriber's channel and
// refuses new ones; a publish after Stop releases nothing.
func TestStopClosesAndRejects(t *testing.T) {
	useTestLibrary(t)
	clock := baseClock()

	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(nil, WithClock(clock.Now), WithDelay(constantDelay(time.Second)))

		_, ch, cancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer cancel()

		f.Stop()
		if _, ok := <-ch; ok {
			t.Error("the subscriber channel stayed open after Stop")
		}
		if _, _, _, err := f.Subscribe(); err == nil {
			t.Error("Subscribe after Stop was accepted")
		}
		f.Publish([]*models.Card{{CardType: "test-ruby", Rarity: 0}})
	})
}

// TestDayChangeResetsToday: crossing UTC midnight resets today's numbers on
// open streams with a fresh snapshot message, keeps the week and the wall,
// and the next subscriber reads the same reset state.
func TestDayChangeResetsToday(t *testing.T) {
	useTestLibrary(t)
	// Half an hour before midnight UTC.
	clock := &fakeClock{t: time.Date(2026, 12, 18, 23, 30, 0, 0, time.UTC)}

	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(nil, WithClock(clock.Now), WithDelay(constantDelay(1000*time.Hour)))
		defer f.Stop()

		_, ch, cancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer cancel()

		f.Publish([]*models.Card{
			{CardType: "test-ruby", Rarity: 4, IndividualValue: 90},
			{CardType: "beowolf", Rarity: 5, IndividualValue: 10},
		})
		if m := <-ch; m.Stats.Today != 2 {
			t.Fatalf("today after the release = %d, want 2", m.Stats.Today)
		}

		// Past midnight: the day timer rolls the day even with no pull.
		clock.Advance(31 * time.Minute)
		m := <-ch
		if m.Kind != KindSnapshot {
			t.Fatalf("message kind %q, want %q", m.Kind, KindSnapshot)
		}
		if m.Stats.Today != 0 {
			t.Errorf("today after the roll = %d, want 0", m.Stats.Today)
		}
		if m.Stats.Week != 2 {
			t.Errorf("week after the roll = %d, want 2: yesterday is in the window", m.Stats.Week)
		}
		if m.Stats.ByRarity != [6]int{} {
			t.Errorf("byRarity after the roll = %v, want zeros", m.Stats.ByRarity)
		}
		if m.Stats.BestToday != nil {
			t.Errorf("bestToday after the roll = %+v, want none", m.Stats.BestToday)
		}
		if m.Stats.LastCollector == nil || m.Stats.LastCollector.CardType != "beowolf" {
			t.Errorf("lastCollector after the roll = %+v, want the beowolf", m.Stats.LastCollector)
		}
		if len(m.Pulls) != 2 {
			t.Errorf("the wall after the roll holds %d pulls, want 2", len(m.Pulls))
		}

		// A new subscriber reads the reset state too.
		snap, _, cancel2, err := f.Subscribe()
		if err != nil {
			t.Fatalf("second Subscribe: %v", err)
		}
		defer cancel2()
		if snap.Stats.Today != 0 || snap.Stats.Week != 2 {
			t.Errorf("snapshot after the roll: today %d week %d, want 0 and 2", snap.Stats.Today, snap.Stats.Week)
		}
	})
}

// TestWeekDropsOldDays: the week counts the last 7 UTC days; a day that
// falls out of the window stops counting.
func TestWeekDropsOldDays(t *testing.T) {
	useTestLibrary(t)
	clock := &fakeClock{t: time.Date(2026, 12, 11, 23, 30, 0, 0, time.UTC)}

	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(nil, WithClock(clock.Now), WithDelay(constantDelay(1000*time.Hour)))
		defer f.Stop()

		_, ch, cancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer cancel()

		f.Publish([]*models.Card{{CardType: "test-ruby", Rarity: 0}})
		if m := <-ch; m.Stats.Week != 1 {
			t.Fatalf("week after the release = %d, want 1", m.Stats.Week)
		}

		// Seven midnights: the pull's day leaves the window on the last one.
		clock.Advance(31 * time.Minute)
		for day := 1; day <= 7; day++ {
			m := <-ch
			want := 1
			if day == 7 {
				want = 0
			}
			if m.Kind != KindSnapshot {
				t.Fatalf("day %d: kind %q, want %q", day, m.Kind, KindSnapshot)
			}
			if m.Stats.Week != want {
				t.Fatalf("day %d: week %d, want %d", day, m.Stats.Week, want)
			}
			clock.Advance(24 * time.Hour)
		}
	})
}

// TestPublishOnNilFeed: a nil *Feed is a no-op, so code may publish
// without checking. Tests build Deps without a feed.
func TestPublishOnNilFeed(t *testing.T) {
	var f *Feed
	f.Publish([]*models.Card{{CardType: "test-ruby", Rarity: 0}})
}

// TestReleaseChunksLargeOpens: an open larger than the wall is released in
// messages of at most 24 pulls, in opening order, keys continuing across
// the batches, and the stats after each batch, so the page still ends on
// the server's numbers.
func TestReleaseChunksLargeOpens(t *testing.T) {
	useTestLibrary(t)
	clock := baseClock()

	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(nil, WithClock(clock.Now), WithDelay(constantDelay(time.Second)))
		defer f.Stop()

		_, ch, cancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer cancel()

		opened := make([]*models.Card, 0, 30)
		for i := 0; i < 30; i++ {
			opened = append(opened, &models.Card{CardType: "test-ruby", Rarity: 0, IndividualValue: float64(i)})
		}
		f.Publish(opened)

		m1 := <-ch
		if m1.Kind != KindPulls {
			t.Fatalf("message kind %q, want %q", m1.Kind, KindPulls)
		}
		if len(m1.Pulls) != 24 {
			t.Fatalf("first message holds %d pulls, want 24", len(m1.Pulls))
		}
		if m1.Pulls[0].IV != opened[0].IndividualValue || m1.Pulls[23].IV != opened[23].IndividualValue {
			t.Fatalf("first message ivs %v..%v, want the first 24 cards", m1.Pulls[0].IV, m1.Pulls[23].IV)
		}
		if m1.Stats.Today != 24 {
			t.Errorf("first message today = %d, want 24", m1.Stats.Today)
		}

		m2 := <-ch
		if len(m2.Pulls) != 6 {
			t.Fatalf("second message holds %d pulls, want 6", len(m2.Pulls))
		}
		if m2.Pulls[0].IV != opened[24].IndividualValue || m2.Pulls[5].IV != opened[29].IndividualValue {
			t.Fatalf("second message ivs %v..%v, want the last 6 cards", m2.Pulls[0].IV, m2.Pulls[5].IV)
		}
		if m2.Stats.Today != 30 || m2.Stats.Week != 30 {
			t.Errorf("second message today %d week %d, want 30", m2.Stats.Today, m2.Stats.Week)
		}

		select {
		case m := <-ch:
			t.Fatalf("a third message arrived: %+v", m)
		default:
		}
	})
}

// TestBestTodayTieKeepsEarliest: two pulls with the same IV keep the one
// released first.
func TestBestTodayTieKeepsEarliest(t *testing.T) {
	useTestLibrary(t)
	clock := baseClock()

	synctest.Test(t, func(t *testing.T) {
		f := NewFeed(nil, WithClock(clock.Now), WithDelay(constantDelay(time.Second)))
		defer f.Stop()

		_, ch, cancel, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		defer cancel()

		f.Publish([]*models.Card{{CardType: "test-ruby", Rarity: 2, IndividualValue: 77.5}})
		<-ch
		f.Publish([]*models.Card{{CardType: "test-weiss", Rarity: 2, IndividualValue: 77.5}})
		<-ch

		snap, _, _, err := f.Subscribe()
		if err != nil {
			t.Fatalf("Subscribe: %v", err)
		}
		if snap.Stats.BestToday == nil || snap.Stats.BestToday.CardType != "test-ruby" {
			t.Errorf("bestToday = %+v, want the earlier ruby", snap.Stats.BestToday)
		}
	})
}

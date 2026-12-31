package pulls

import (
	"context"
	"errors"
	"math/rand"
	"strconv"
	"sync"
	"time"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Kind says what a stream message carries: a fresh snapshot (a new UTC day)
// or the pulls of one released open.
type Kind string

const (
	KindSnapshot Kind = "snapshot"
	KindPulls    Kind = "pulls"
)

// Message is one update on a subscriber's channel.
type Message struct {
	Kind Kind
	Update
}

const (
	// SubscriberBuffer is how many messages a subscriber's channel holds
	// before it counts as fallen behind.
	SubscriberBuffer = 16
	// MaxSubscribers is how many streams may be open at once; the next one
	// gets an error, which web/stats turns into a 503.
	MaxSubscribers = 500
	// latestKept is how many pulls the feed keeps in memory.
	latestKept = 24
	// loadedAtSlack is added to a loaded pull's ledger time, so its public
	// at sits in the middle of the live release delay. The sum is then cut to
	// the minute: subtracting the slack does not give the pull's real time.
	loadedAtSlack = 15 * time.Second
)

// ErrFull reports that every stream slot is taken.
var ErrFull = errors.New("pulls: too many subscribers")

// ErrStopped reports that the feed is no longer running.
var ErrStopped = errors.New("pulls: feed stopped")

// dayCount is one UTC day's pulls: the total, and today's split by rarity.
type dayCount struct {
	total    int
	byRarity [6]int
}

type subscriber struct {
	ch chan Message
}

// Feed holds the wall and the stats, in memory, filled once at startup by
// Load. Only Older, for visitors who scroll past the wall, reads the
// database after that.
type Feed struct {
	db *models.DB

	// now and delay are the clock and the release delay, injectable for
	// tests. delay returns the random 10 to 20 seconds.
	now   func() time.Time
	delay func() time.Duration

	stopOnce sync.Once
	stopCh   chan struct{}
	wg       sync.WaitGroup

	mu      sync.Mutex
	stopped bool
	keys    *keyer
	// latest is the wall, newest first, at most latestKept pulls.
	latest []Pull
	// day is the current UTC day at midnight; days holds its counts and the
	// six before it. rollDay drops what leaves the 7-day window.
	day  time.Time
	days map[time.Time]dayCount

	bestToday     *Pull
	lastCollector *Pull

	subs    map[uint64]*subscriber
	nextSub uint64

	// olderSlots bounds how many Older reads run at once.
	olderSlots chan struct{}
}

// Option adjusts a Feed.
type Option func(*Feed)

// WithClock replaces the wall clock.
func WithClock(now func() time.Time) Option {
	return func(f *Feed) { f.now = now }
}

// WithDelay replaces the random release delay.
func WithDelay(delay func() time.Duration) Option {
	return func(f *Feed) { f.delay = delay }
}

// WithSecret derives the pulls' public keys from a secret, so they stay the
// same across restarts. Without one they change with every process.
func WithSecret(secret string) Option {
	return func(f *Feed) { f.keys = newKeyer(secret) }
}

// NewFeed builds a feed over the database. The DB may be nil for tests that
// never call Load. The feed runs until Stop.
func NewFeed(db *models.DB, opts ...Option) *Feed {
	f := &Feed{
		db:  db,
		now: time.Now,
		delay: func() time.Duration {
			return 10*time.Second + time.Duration(rand.Int63n(int64(10*time.Second)))
		},
		stopCh: make(chan struct{}),
		latest: make([]Pull, 0, latestKept),
		days:   map[time.Time]dayCount{},
		subs:   map[uint64]*subscriber{},
		day:    utcDay(time.Now()),

		olderSlots: make(chan struct{}, maxOlderReads),
	}
	for _, opt := range opts {
		opt(f)
	}
	if f.keys == nil {
		f.keys = newKeyer("")
	}
	f.day = utcDay(f.now())

	// The day changes even with no pull: watch for the next midnight.
	f.wg.Add(1)
	go f.runDayLoop()

	return f
}

// runDayLoop rolls the day at the next UTC midnight, over and over. The
// wait is recomputed from the clock every round, so a clock that jumps
// forward still rolls within a second.
func (f *Feed) runDayLoop() {
	defer f.wg.Done()
	for {
		f.mu.Lock()
		wait := f.day.Add(24 * time.Hour).Sub(f.now())
		f.mu.Unlock()
		if wait <= 0 {
			wait = time.Second
		}

		t := time.NewTimer(wait)
		select {
		case <-t.C:
		case <-f.stopCh:
			t.Stop()
			return
		}

		f.mu.Lock()
		f.rollDayLocked(utcDay(f.now()))
		f.mu.Unlock()
	}
}

// utcDay is the midnight of t's UTC day.
func utcDay(t time.Time) time.Time {
	return t.UTC().Truncate(24 * time.Hour)
}

// Load fills the feed from the ledger's card.created events: the counts per
// UTC day and rarity over the last 7 UTC days as one aggregate, the latest
// 24 pulls, today's best IV and the last rarity 5 pull as small queries. A
// card an admin gave is not a pull.
// Rows whose data misses keys are tolerated, like the rollup tolerates them.
func (f *Feed) Load(ctx context.Context) error {
	if f.db == nil {
		return errors.New("pulls: no database to load from")
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	day := utcDay(f.now())
	f.day = day

	// Counts per day and rarity, one aggregate over the window.
	start := day.AddDate(0, 0, -6)
	type countRow struct {
		Day    time.Time
		Rarity string
		N      int
	}
	counts, err := ant.Raw[countRow](f.db, `
SELECT (at AT TIME ZONE 'UTC')::date AS day,
       COALESCE(data->>'rarity', '') AS rarity,
       COUNT(*)::int AS n
FROM events
WHERE kind = 'card.created' AND source <> 'admin' AND at >= $1
GROUP BY 1, 2`, start).All(ctx)
	if err != nil {
		return err
	}
	for _, row := range counts {
		d := utcDay(row.Day)
		if d.Before(start) || d.After(day) {
			continue
		}
		dc := f.days[d]
		dc.total += row.N
		if r, err := strconv.Atoi(row.Rarity); err == nil && r >= 0 && r <= 5 {
			dc.byRarity[r] += row.N
		}
		f.days[d] = dc
	}

	// The latest 24 pulls, read newest first and keyed oldest first.
	rows, err := ant.Raw[eventRow](f.db, `
SELECT at, card_id,
       COALESCE(data->>'type', '') AS card_type,
       COALESCE(data->>'rarity', '') AS rarity,
       COALESCE(data->>'iv', '') AS iv
FROM events
WHERE kind = 'card.created' AND source <> 'admin'
ORDER BY at DESC, id DESC
LIMIT $1`, latestKept).All(ctx)
	if err != nil {
		return err
	}
	for i := len(rows) - 1; i >= 0; i-- {
		p := f.pullOfRow(rows[i])
		f.rememberLoadedLocked(p, utcDay(rows[i].At))
	}

	// Today's best IV: highest wins, earliest wins a tie. The regex keeps
	// rows with no usable iv out of the cast.
	best, err := ant.Raw[eventRow](f.db, `
SELECT at, card_id,
       COALESCE(data->>'type', '') AS card_type,
       COALESCE(data->>'rarity', '') AS rarity,
       COALESCE(data->>'iv', '') AS iv
FROM events
WHERE kind = 'card.created' AND source <> 'admin' AND at >= $1 AND at < $2
  AND data->>'iv' ~ '^[0-9]+(\.[0-9]+)?$'
ORDER BY (data->>'iv')::double precision DESC, at ASC
LIMIT 1`, day, day.Add(24*time.Hour)).First(ctx)
	switch {
	case models.IsNotFound(err):
	case err != nil:
		return err
	default:
		p := f.pullOfRow(*best)
		// The wall may already have set it; an equal IV changes nothing.
		if f.bestToday == nil || p.IV > f.bestToday.IV {
			f.bestToday = &p
		}
	}

	// The last rarity 5 pull, any day.
	last, err := ant.Raw[eventRow](f.db, `
SELECT at, card_id,
       COALESCE(data->>'type', '') AS card_type,
       COALESCE(data->>'rarity', '') AS rarity,
       COALESCE(data->>'iv', '') AS iv
FROM events
WHERE kind = 'card.created' AND source <> 'admin' AND data->>'rarity' = '5'
ORDER BY at DESC, id DESC
LIMIT 1`).First(ctx)
	switch {
	case models.IsNotFound(err):
	case err != nil:
		return err
	default:
		p := f.pullOfRow(*last)
		// The wall may already have set it; only a newer one replaces it.
		if f.lastCollector == nil || p.At.After(f.lastCollector.At) {
			f.lastCollector = &p
		}
	}

	return nil
}

// eventRow is what the feed reads of one card.created event.
type eventRow struct {
	At       time.Time
	CardID   *uuid.UUID
	CardType string
	Rarity   string
	IV       string
}

// pullOfRow turns one ledger row into a pull, public at the ledger time
// plus the loaded slack, to the minute. A rarity or iv the row does not
// carry stays 0.
func (f *Feed) pullOfRow(row eventRow) Pull {
	var id uuid.UUID
	if row.CardID != nil {
		id = *row.CardID
	}
	p := Pull{
		Key:      f.keys.of(id),
		CardType: row.CardType,
		Rarity:   0,
		IV:       0,
		At:       row.At.Add(loadedAtSlack).UTC().Truncate(time.Minute),
	}
	if r, err := strconv.Atoi(row.Rarity); err == nil {
		p.Rarity = r
	}
	if iv, err := strconv.ParseFloat(row.IV, 64); err == nil {
		p.IV = iv
	}
	if def := cards.Cards[row.CardType]; def != nil {
		p.Name = def.Name
		p.Grimm = def.Type == cards.CardTypeGrimm
	} else {
		p.Name = row.CardType
	}
	return p
}

// Publish copies what it needs from the open right away and returns at
// once; the whole open is released as one update after the random delay. A
// nil feed (tests without one) makes this a no-op.
func (f *Feed) Publish(opened []*models.Card) {
	if f == nil || len(opened) == 0 {
		return
	}

	pulls := make([]Pull, 0, len(opened))
	for _, c := range opened {
		p := Pull{
			Key:      f.keys.of(c.ID),
			CardType: c.CardType,
			Rarity:   c.Rarity,
			IV:       c.IndividualValue,
		}
		if def := c.Primitive(); def != nil {
			p.Name = def.Name
			p.Grimm = def.Type == cards.CardTypeGrimm
		} else {
			p.Name = c.CardType
		}
		pulls = append(pulls, p)
	}

	f.mu.Lock()
	if f.stopped {
		f.mu.Unlock()
		return
	}
	f.wg.Add(1)
	delay := f.delay()
	f.mu.Unlock()

	go func() {
		defer f.wg.Done()
		t := time.NewTimer(delay)
		defer t.Stop()
		select {
		case <-t.C:
		case <-f.stopCh:
			return
		}
		f.release(pulls)
	}()
}

// release lands one open on the wall and on every subscriber.
func (f *Feed) release(pulls []Pull) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopped {
		return
	}

	now := f.now()
	f.rollDayLocked(utcDay(now))

	// An open larger than the wall is split into messages of at most
	// latestKept pulls, in opening order and with the stats
	// taken after each batch, so no message breaks the at-most-24 contract
	// and the page's numbers still end on the server's.
	for start := 0; start < len(pulls); start += latestKept {
		end := min(start+latestKept, len(pulls))
		upd := Update{Pulls: make([]Pull, 0, end-start)}
		for _, p := range pulls[start:end] {
			p.At = now.UTC().Truncate(time.Second)
			f.rememberLocked(p, f.day)
			upd.Pulls = append(upd.Pulls, p)
		}
		upd.Stats = f.statsLocked()

		f.broadcastLocked(Message{Kind: KindPulls, Update: upd})
	}
}

// rememberLocked puts one released pull on the wall and into its day's
// counts. day is the pull's own UTC day: a release is always today, a
// loaded pull may not be. The best and collector slots follow the same tie
// rules as the SQL: a strictly better IV, and a strictly newer rarity 5.
func (f *Feed) rememberLocked(p Pull, day time.Time) {
	f.putLocked(p, day, true)
}

// rememberLoadedLocked puts one loaded pull on the wall. Its day's counts
// are already in, from the aggregate query: counting it again would double
// every loaded day.
func (f *Feed) rememberLoadedLocked(p Pull, day time.Time) {
	f.putLocked(p, day, false)
}

func (f *Feed) putLocked(p Pull, day time.Time, count bool) {
	f.latest = append([]Pull{p}, f.latest...)
	if len(f.latest) > latestKept {
		f.latest = f.latest[:latestKept]
	}

	if count {
		dc := f.days[day]
		dc.total++
		if p.Rarity >= 0 && p.Rarity <= 5 {
			dc.byRarity[p.Rarity]++
		}
		f.days[day] = dc
	}

	if day.Equal(f.day) && (f.bestToday == nil || p.IV > f.bestToday.IV) {
		f.bestToday = &p
	}
	if p.Rarity == 5 && (f.lastCollector == nil || p.At.After(f.lastCollector.At)) {
		f.lastCollector = &p
	}
}

// rollDayLocked moves to the given UTC day when it changed: today's numbers
// reset, days that left the 7-day window are dropped, and open streams get
// a fresh snapshot.
func (f *Feed) rollDayLocked(day time.Time) {
	if day.Equal(f.day) {
		return
	}
	f.day = day

	oldest := day.AddDate(0, 0, -6)
	for d := range f.days {
		if d.Before(oldest) {
			delete(f.days, d)
		}
	}
	f.bestToday = nil

	if len(f.subs) > 0 {
		f.broadcastLocked(Message{Kind: KindSnapshot, Update: f.snapshotLocked()})
	}
}

// Subscribe returns the current snapshot and a channel of messages, taken
// under one lock so no release can land between the two. The cancel func
// ends the subscription; it is safe to call twice, and after the feed
// dropped the subscriber for falling behind. The channel closes when the
// subscription ends, whoever ends it.
func (f *Feed) Subscribe() (Update, <-chan Message, func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.stopped {
		return Update{}, nil, nil, ErrStopped
	}
	f.rollDayLocked(utcDay(f.now()))
	if len(f.subs) >= MaxSubscribers {
		return Update{}, nil, nil, ErrFull
	}

	f.nextSub++
	id := f.nextSub
	sub := &subscriber{ch: make(chan Message, SubscriberBuffer)}
	f.subs[id] = sub

	cancel := func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.removeLocked(id, sub)
	}

	return f.snapshotLocked(), sub.ch, cancel, nil
}

// removeLocked ends one subscription, only when it is still the feed's to
// end: a dropped subscriber's entry is already gone.
func (f *Feed) removeLocked(id uint64, sub *subscriber) {
	if f.subs[id] != sub {
		return
	}
	delete(f.subs, id)
	close(sub.ch)
}

// broadcastLocked hands one message to every subscriber. One whose buffer
// is full is dropped, closed, and never blocks the others.
func (f *Feed) broadcastLocked(m Message) {
	for id, sub := range f.subs {
		select {
		case sub.ch <- m:
		default:
			delete(f.subs, id)
			close(sub.ch)
		}
	}
}

// snapshotLocked builds an update from the current state, on fresh memory
// the feed later mutates never touches.
func (f *Feed) snapshotLocked() Update {
	upd := Update{
		Pulls: make([]Pull, len(f.latest)),
		Stats: f.statsLocked(),
	}
	copy(upd.Pulls, f.latest)
	return upd
}

// statsLocked sums the 7-day window the day map holds.
func (f *Feed) statsLocked() Stats {
	var s Stats
	for d, dc := range f.days {
		if d.Equal(f.day) {
			s.Today = dc.total
			s.ByRarity = dc.byRarity
		}
		s.Week += dc.total
	}
	if f.bestToday != nil {
		p := *f.bestToday
		s.BestToday = &p
	}
	if f.lastCollector != nil {
		p := *f.lastCollector
		s.LastCollector = &p
	}
	return s
}

// Stop ends the timers and goroutines, and closes every subscriber's
// channel. Calling it twice is fine.
func (f *Feed) Stop() {
	if f == nil {
		return
	}
	f.stopOnce.Do(func() {
		close(f.stopCh)

		f.mu.Lock()
		f.stopped = true
		for id, sub := range f.subs {
			delete(f.subs, id)
			close(sub.ch)
		}
		f.mu.Unlock()
	})
	f.wg.Wait()
}

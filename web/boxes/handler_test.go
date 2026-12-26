package boxes

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	appenv "github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pulls"
	"github.com/yyewolf/rwbyadv3/web/session"
	"github.com/yyewolf/rwbyadv3/web/views"
)

var idSeq atomic.Int64

// testGuard stands in for the login middleware: the request names its player
// in X-Test-Player and gets a session for them, as a bearer token would.
func testGuard(params ...string) operationOption {
	return func(o *huma.Operation) {
		o.Middlewares = huma.Middlewares{func(ctx huma.Context, next func(huma.Context)) {
			sess := &models.Cookie{PlayerID: ctx.Header("X-Test-Player")}
			next(huma.WithContext(ctx, session.WithSession(ctx.Context(), sess)))
		}}
	}
}

// fakeAnnouncer records pull announcements instead of posting them.
type fakeAnnouncer struct {
	calls []fakeCall
	err   error
}

type fakeCall struct {
	channelID string
	text      string
}

func (a *fakeAnnouncer) Announce(ctx context.Context, channelID, text string) error {
	a.calls = append(a.calls, fakeCall{channelID, text})
	return a.err
}

// fakeOpen stands in for lootbox.Open with a canned answer.
func fakeOpen(res *lootbox.OpenResult, err error) func(context.Context, *models.DB, lootbox.OpenRequest) (*lootbox.OpenResult, error) {
	return func(context.Context, *models.DB, lootbox.OpenRequest) (*lootbox.OpenResult, error) {
		return res, err
	}
}

// testCards is a hand-built library: two White Fang families, all four
// Team RWBY members, and a card released today so its newness boost is
// running.
func testCards() map[string]*cards.Card {
	return map[string]*cards.Card{
		"test-ruby":             {ID: "test-ruby", Name: "Ruby Rose", Categories: []string{"Team RWBY"}},
		"test-weiss":            {ID: "test-weiss", Name: "Weiss Schnee", Categories: []string{"Team RWBY"}},
		"test-blake":            {ID: "test-blake", Name: "Blake Belladonna", Categories: []string{"Team RWBY"}},
		"test-yang":             {ID: "test-yang", Name: "Yang Xiao Long", Categories: []string{"Team RWBY"}},
		"white-fang-grunt":      {ID: "white-fang-grunt", Name: "White Fang Grunt", Categories: []string{"White Fang"}},
		"white-fang-lieutenant": {ID: "white-fang-lieutenant", Name: "White Fang Lieutenant", Categories: []string{"White Fang"}},
		"brand-new-card":        {ID: "brand-new-card", Name: "Brand New Card", Released: time.Now().Format("2006-01-02")},
	}
}

// useTestCards points the global card library at the hand-built test
// library and restores it when the test ends.
func useTestCards(t *testing.T) map[string]*cards.Card {
	t.Helper()

	cs := testCards()
	old := cards.Cards
	cards.Cards = cs
	t.Cleanup(func() { cards.Cards = old })

	return cs
}

type env struct {
	db        *models.DB
	api       humatest.TestAPI
	announcer *fakeAnnouncer
	handler   *BoxesApiHandler
}

func newEnv(t *testing.T) *env {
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

	// Seed the card type rows so rolled cards satisfy the cards.card_type
	// foreign key.
	cs := useTestCards(t)
	for id, c := range cs {
		row := &models.CardType{
			ID:          id,
			Name:        c.Name,
			SCategories: strings.ToLower(strings.Join(c.Categories, ";")),
		}
		if _, err := db.CardTypes.Upsert(t.Context(), row, ant.OnConflict(&models.CardTypes.ID)); err != nil {
			t.Fatal(err)
		}
	}

	cfg := &appenv.Config{}
	cfg.App.BackpackSize = 20
	announcer := &fakeAnnouncer{}
	h := &BoxesApiHandler{
		deps: &deps.Deps{
			Rand:   lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)),
			DB:     db,
			Config: cfg,
		},
		open:     lootbox.Open,
		announce: announcer,
	}
	_, tapi := humatest.New(t, huma.DefaultConfig("test", "1"))
	g := huma.NewGroup(tapi, "/apis/boxes")
	h.register(g, testGuard)
	return &env{db: db, api: tapi, announcer: announcer, handler: h}
}

func (e *env) player(t *testing.T) *models.Player {
	t.Helper()
	p := models.NewPlayer(
		strconv.FormatInt(time.Now().UnixNano()+idSeq.Add(1), 10),
		"boxes-"+strconv.FormatInt(idSeq.Load(), 10),
	)
	if err := e.db.Players.Insert(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = e.db.ActivityLaunches.Where(ant.Eq(&models.ActivityLaunches.PlayerID, p.ID)).Delete(ctx)
		_, _ = e.db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, p.ID)).Delete(ctx)
		_, _ = e.db.Cards.Where(ant.Eq(&models.Cards.PlayerID, p.ID)).Delete(ctx)
		_, _ = e.db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Delete(ctx)
	})
	return p
}

// launch records a launch of the player in an instance.
func (e *env) launch(t *testing.T, playerID, instanceID, kind, channelID string) {
	t.Helper()
	if err := e.db.RecordLaunch(t.Context(), &models.ActivityLaunch{
		InstanceID: instanceID,
		PlayerID:   playerID,
		Kind:       kind,
		ChannelID:  channelID,
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
}

// box grants one box row.
func (e *env) box(t *testing.T, playerID string, box *models.LootBox) {
	t.Helper()
	box.PlayerID = playerID
	if err := e.db.LootBoxes.Insert(t.Context(), box); err != nil {
		t.Fatal(err)
	}
}

// giveCard inserts one card of a card type into the player's backpack.
func (e *env) giveCard(t *testing.T, playerID, cardType string) {
	t.Helper()
	c := &models.Card{
		PlayerID:  playerID,
		CardType:  cardType,
		Available: true,
		Level:     1,
		Metadata:  models.CardMetadata{Location: "inventory"},
		OwnedAt:   time.Now(),
	}
	c.ExperiencePointsThreshold = c.GetNextLevelXP()
	if err := e.db.Cards.Insert(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

// call sends a request as player and decodes the answer's data into out.
func (e *env) call(t *testing.T, player, method, path string, body any, out any) int {
	t.Helper()
	args := []any{"X-Test-Player: " + player}
	if body != nil {
		args = append(args, body)
	}
	resp := e.api.Do(method, "/apis/boxes"+path, args...)
	var env struct {
		Data  json.RawMessage `json:"data"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s %s: %v: %s", method, path, err, resp.Body.String())
	}
	if resp.Code == http.StatusOK && out != nil {
		if err := json.Unmarshal(env.Data, out); err != nil {
			t.Fatal(err)
		}
	}
	if resp.Code != http.StatusOK && env.Error != nil {
		if m, ok := out.(*string); ok {
			*m = env.Error.Message
		}
	}
	return resp.Code
}

// TestShelf: the shelf groups the boxes onto rows in display order, counts
// the bulk-able boxes and the free slots, and lists the cards whose
// newness boost is running.
func TestShelf(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)
	e.box(t, p.ID, &models.LootBox{Type: models.LootBoxClassic})
	e.box(t, p.ID, &models.LootBox{Type: models.LootBoxClassic})
	e.box(t, p.ID, &models.LootBox{Type: models.LootBoxRare})
	setID := "White Fang"
	e.box(t, p.ID, &models.LootBox{Type: models.LootBoxSpecial, SetID: &setID})

	var shelf Shelf
	if code := e.call(t, p.ID, "GET", "", nil, &shelf); code != 200 {
		t.Fatalf("shelf: %d", code)
	}

	wantKinds := []string{"classic", "rare", "set:White Fang"}
	if len(shelf.Rows) != len(wantKinds) {
		t.Fatalf("%d rows, want %d: %+v", len(shelf.Rows), len(wantKinds), shelf.Rows)
	}
	for i, want := range wantKinds {
		if shelf.Rows[i].Kind != want {
			t.Fatalf("row %d = %q, want %q", i, shelf.Rows[i].Kind, want)
		}
	}
	if shelf.Rows[0].Count != 2 || shelf.Rows[1].Count != 1 || shelf.Rows[2].Count != 1 {
		t.Fatalf("counts = %+v", shelf.Rows)
	}
	if shelf.Rows[2].Label != "White Fang" || shelf.Rows[2].Tier != "special" {
		t.Fatalf("set row = %+v, want the White Fang name on the special tier", shelf.Rows[2])
	}

	if shelf.BulkCount != 3 {
		t.Fatalf("bulkCount = %d, want 3", shelf.BulkCount)
	}
	// Backpack level 1 × 20, no cards, nothing reserved.
	if shelf.FreeSlots != 20 {
		t.Fatalf("freeSlots = %d, want 20", shelf.FreeSlots)
	}

	if len(shelf.Banners) != 1 || shelf.Banners[0].CardType != "brand-new-card" || shelf.Banners[0].Name != "Brand New Card" {
		t.Fatalf("banners = %+v, want only brand-new-card", shelf.Banners)
	}
}

// TestShelfEmptyListsAreArrays: with no boxes and no new card, rows and
// banners are [] and never null: the Activity reads their length, and a
// null crashed the page into SvelteKit's 500 screen on preprod.
func TestShelfEmptyListsAreArrays(t *testing.T) {
	e := newEnv(t)
	old := cards.Cards
	cards.Cards = map[string]*cards.Card{"test-ruby": {ID: "test-ruby", Name: "Ruby Rose"}}
	t.Cleanup(func() { cards.Cards = old })
	p := e.player(t)

	resp := e.api.Do("GET", "/apis/boxes", "X-Test-Player: "+p.ID)
	if resp.Code != http.StatusOK {
		t.Fatalf("shelf: %d %s", resp.Code, resp.Body.String())
	}
	var raw struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"rows", "banners"} {
		if got := string(raw.Data[field]); got != "[]" {
			t.Errorf("%s = %s, want []", field, got)
		}
	}
}

// TestOpenBulk: opening the whole bulk shelf takes the classic and rare
// boxes, classic first, and leaves the set box alone.
func TestOpenBulk(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)
	e.box(t, p.ID, &models.LootBox{Type: models.LootBoxClassic})
	e.box(t, p.ID, &models.LootBox{Type: models.LootBoxClassic})
	e.box(t, p.ID, &models.LootBox{Type: models.LootBoxRare})
	setID := "White Fang"
	e.box(t, p.ID, &models.LootBox{Type: models.LootBoxSpecial, SetID: &setID})

	var opened Opened
	if code := e.call(t, p.ID, "POST", "/open", map[string]any{"kind": "", "count": -1}, &opened); code != 200 {
		t.Fatalf("open: %d", code)
	}

	if len(opened.Cards) != 3 {
		t.Fatalf("%d cards, want 3", len(opened.Cards))
	}
	if opened.Left != 0 {
		t.Fatalf("left = %d, want 0", opened.Left)
	}
	for _, c := range opened.Cards {
		if c.ID == "" || c.CardType == "" || c.Name == "" {
			t.Fatalf("opened card = %+v, want an id, a card type and a name", c)
		}
	}

	boxes, err := e.db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, p.ID)).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(boxes) != 1 || boxes[0].Type != models.LootBoxSpecial {
		t.Fatalf("left %d box(es), want only the set one", len(boxes))
	}
}

// TestOpenUnknownKind: a kind the shelf does not hold is a conflict.
func TestOpenUnknownKind(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)

	var msg string
	if code := e.call(t, p.ID, "POST", "/open", map[string]any{"kind": "no-such-kind", "count": 1}, &msg); code != http.StatusConflict {
		t.Fatalf("open: %d", code)
	}
	if msg != "You don't have any more of these loot boxes" {
		t.Fatalf("message = %q", msg)
	}
}

// TestOpenBackpackFull: a full backpack refuses the open with its own
// message.
func TestOpenBackpackFull(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)
	e.box(t, p.ID, &models.LootBox{Type: models.LootBoxClassic})
	if _, err := e.db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Update(t.Context(),
		ant.Set(&models.Players.BackpackReservedSlots, int64(20)),
	); err != nil {
		t.Fatal(err)
	}

	var msg string
	if code := e.call(t, p.ID, "POST", "/open", map[string]any{"kind": "classic", "count": 1}, &msg); code != http.StatusConflict {
		t.Fatalf("open: %d", code)
	}
	if msg != "Your backpack is full" {
		t.Fatalf("message = %q", msg)
	}
}

// TestOpenReportsNewBadges: the open that completes a team names the badge
// in its answer, for the Activity to show a line for it.
func TestOpenReportsNewBadges(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)
	// Ruby, Weiss and Yang leave Blake as the missing member.
	for _, cardType := range []string{"test-ruby", "test-weiss", "test-yang"} {
		e.giveCard(t, p.ID, cardType)
	}
	cardID := "test-blake"
	e.box(t, p.ID, &models.LootBox{Type: models.LootBoxSpecial, CardTypeID: &cardID})

	var opened Opened
	if code := e.call(t, p.ID, "POST", "/open", map[string]any{"kind": "card", "count": 1}, &opened); code != 200 {
		t.Fatalf("open: %d", code)
	}
	if len(opened.Cards) != 1 || opened.Cards[0].CardType != "test-blake" {
		t.Fatalf("cards = %+v, want the Blake card", opened.Cards)
	}
	want := []views.BadgeView{{ID: "team-rwby", Name: "RWBY Fan", Emoji: "🌹"}}
	if !slices.Equal(opened.NewBadges, want) {
		t.Fatalf("newBadges = %+v, want %+v", opened.NewBadges, want)
	}
}

// TestOpenNewBadgesAlwaysList: with nothing newly earned the open still
// sends newBadges as [], never null: the Activity reads its length, and a
// null crashed the shelf rows the same way on preprod.
func TestOpenNewBadgesAlwaysList(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)
	e.handler.open = fakeOpen(&lootbox.OpenResult{
		Cards: []*models.Card{{CardType: "test-ruby"}},
	}, nil)

	resp := e.api.Do("POST", "/apis/boxes/open", "X-Test-Player: "+p.ID, map[string]any{"kind": "special", "count": 1})
	if resp.Code != http.StatusOK {
		t.Fatalf("open: %d %s", resp.Code, resp.Body.String())
	}
	var raw struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if got := string(raw.Data["newBadges"]); got != "[]" {
		t.Errorf("newBadges = %s, want []", got)
	}
}

// TestPullAnnouncements: only Legendary and Collector pulls get a line,
// in opening order.
func TestPullAnnouncements(t *testing.T) {
	useTestCards(t)

	r0 := &models.Card{CardType: "test-ruby"}
	r4 := &models.Card{CardType: "test-ruby", Rarity: 4}
	r5 := &models.Card{CardType: "test-ruby", Rarity: 5}

	got := pullAnnouncements("Yang", []*models.Card{r0, r4, r5})
	if len(got) != 2 {
		t.Fatalf("%d lines, want 2: %v", len(got), got)
	}
	if want := "Yang pulled a ♧ Legendary Ruby Rose!"; got[0] != want {
		t.Fatalf("line %q, want %q", got[0], want)
	}
	if want := "Yang pulled a ☆ Collector Ruby Rose!"; got[1] != want {
		t.Fatalf("line %q, want %q", got[1], want)
	}
}

// TestOpenAnnouncesPull: a rarity ≥ 5 answer announces in the channel the
// player's /open launch of the instance ran in.
func TestOpenAnnouncesPull(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)
	e.handler.open = fakeOpen(&lootbox.OpenResult{
		Cards: []*models.Card{{CardType: "test-ruby", Rarity: 5}},
	}, nil)
	e.launch(t, p.ID, "i1", models.LaunchBoxes, "c1")

	var opened Opened
	if code := e.call(t, p.ID, "POST", "/open", map[string]any{"kind": "special", "count": 1, "instance": "i1"}, &opened); code != 200 {
		t.Fatalf("open: %d", code)
	}

	if len(e.announcer.calls) != 1 {
		t.Fatalf("%d announcements, want 1: %+v", len(e.announcer.calls), e.announcer.calls)
	}
	got := e.announcer.calls[0]
	if got.channelID != "c1" {
		t.Fatalf("announced in %q, want c1", got.channelID)
	}
	if want := p.Username + " pulled a ☆ Collector Ruby Rose!"; got.text != want {
		t.Fatalf("announcement %q, want %q", got.text, want)
	}
}

// TestOpenNoIntentNoAnnouncement: without an intent nothing is announced,
// and the pull still opens.
func TestOpenNoIntentNoAnnouncement(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)
	e.handler.open = fakeOpen(&lootbox.OpenResult{
		Cards: []*models.Card{{CardType: "test-ruby", Rarity: 4}},
	}, nil)

	var opened Opened
	if code := e.call(t, p.ID, "POST", "/open", map[string]any{"kind": "special", "count": 1}, &opened); code != 200 {
		t.Fatalf("open: %d", code)
	}
	if len(opened.Cards) != 1 {
		t.Fatalf("%d cards, want 1", len(opened.Cards))
	}
	if len(e.announcer.calls) != 0 {
		t.Fatalf("%d announcements, want none", len(e.announcer.calls))
	}
}

// TestOpenAnnouncerErrorStillSucceeds: an announcement that fails never
// fails the open.
func TestOpenAnnouncerErrorStillSucceeds(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)
	e.handler.open = fakeOpen(&lootbox.OpenResult{
		Cards: []*models.Card{{CardType: "test-ruby", Rarity: 4}},
	}, nil)
	e.announcer.err = errors.New("discord is down")
	e.launch(t, p.ID, "i1", models.LaunchBoxes, "c1")

	var opened Opened
	if code := e.call(t, p.ID, "POST", "/open", map[string]any{"kind": "special", "count": 1, "instance": "i1"}, &opened); code != 200 {
		t.Fatalf("open: %d", code)
	}
	if len(opened.Cards) != 1 {
		t.Fatalf("%d cards, want 1", len(opened.Cards))
	}
}

// TestOpenOtherLaunchNoAnnouncement: a pull in an instance the player did
// not launch with /open, or with a launch of another kind, is not announced.
func TestOpenOtherLaunchNoAnnouncement(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)
	e.handler.open = fakeOpen(&lootbox.OpenResult{
		Cards: []*models.Card{{CardType: "test-ruby", Rarity: 5}},
	}, nil)
	e.launch(t, p.ID, "i1", models.LaunchBoxes, "c1")
	e.launch(t, p.ID, "i2", models.LaunchTrade, "c2")

	for _, instance := range []string{"", "i2", "i3"} {
		var opened Opened
		if code := e.call(t, p.ID, "POST", "/open", map[string]any{"kind": "special", "count": 1, "instance": instance}, &opened); code != 200 {
			t.Fatalf("open in %q: %d", instance, code)
		}
	}
	if len(e.announcer.calls) != 0 {
		t.Fatalf("%d announcements, want none: %+v", len(e.announcer.calls), e.announcer.calls)
	}
}

// TestOpenPublishesToStatsFeed: a successful open hands its cards to the
// public stats feed, which releases them as one update after its delay.
func TestOpenPublishesToStatsFeed(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)

	feed := pulls.NewFeed(nil, pulls.WithDelay(func() time.Duration { return 5 * time.Millisecond }))
	defer feed.Stop()
	e.handler.deps.Pulls = feed

	_, ch, cancel, err := feed.Subscribe()
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer cancel()

	e.handler.open = fakeOpen(&lootbox.OpenResult{
		Cards: []*models.Card{
			{CardType: "test-ruby", Rarity: 4, IndividualValue: 90},
			{CardType: "white-fang-grunt", Rarity: 0, IndividualValue: 30},
		},
	}, nil)

	var opened Opened
	if code := e.call(t, p.ID, "POST", "/open", map[string]any{"kind": "special", "count": 1}, &opened); code != 200 {
		t.Fatalf("open: %d", code)
	}

	select {
	case m := <-ch:
		if m.Kind != pulls.KindPulls {
			t.Fatalf("message kind %q, want %q", m.Kind, pulls.KindPulls)
		}
		if len(m.Pulls) != 2 {
			t.Fatalf("%d pulls in the release, want the whole open", len(m.Pulls))
		}
		if m.Pulls[0].Name != "Ruby Rose" || m.Pulls[1].Name != "White Fang Grunt" {
			t.Fatalf("pulls = %+v, want the library names", m.Pulls)
		}
		if m.Stats.Today != 2 {
			t.Errorf("today = %d, want 2", m.Stats.Today)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the open was never published")
	}
}

// TestOpenFailureDoesNotPublish: an open that fails publishes nothing.
func TestOpenFailureDoesNotPublish(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)

	feed := pulls.NewFeed(nil, pulls.WithDelay(func() time.Duration { return 5 * time.Millisecond }))
	defer feed.Stop()
	e.handler.deps.Pulls = feed

	_, ch, cancel, err := feed.Subscribe()
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer cancel()

	e.handler.open = fakeOpen(nil, errors.New("boom"))

	var msg string
	if code := e.call(t, p.ID, "POST", "/open", map[string]any{"kind": "special", "count": 1}, &msg); code != http.StatusInternalServerError {
		t.Fatalf("open: %d", code)
	}

	// Thirty release delays' worth of nothing.
	time.Sleep(150 * time.Millisecond)
	select {
	case m := <-ch:
		t.Fatalf("a failed open was published: %+v", m)
	default:
	}
}

// TestIntentLandsOncePerInstance: a /open launch lands its own instance
// once, and no other instance.
func TestIntentLandsOncePerInstance(t *testing.T) {
	e := newEnv(t)
	p := e.player(t)
	e.launch(t, p.ID, "i1", models.LaunchBoxes, "c1")
	e.launch(t, p.ID, "i2", models.LaunchTrade, "")

	land := func(instance string) bool {
		var got LandingOutput
		if code := e.call(t, p.ID, "GET", "/intent?instance="+instance, nil, &got); code != 200 {
			t.Fatalf("intent in %q: %d", instance, code)
		}
		return got.Land
	}
	if land("i3") || land("i2") {
		t.Fatal("landed on the boxes in an instance /open did not launch")
	}
	if !land("i1") {
		t.Fatal("did not land on the boxes in the /open instance")
	}
	if land("i1") {
		t.Fatal("landed twice")
	}
}

// The stdlib mux refuses patterns that overlap without one being more
// specific, and it does so at registration: the production router must
// take all the routes.
func TestRoutesRegisterOnMux(t *testing.T) {
	mux := http.NewServeMux()
	a := humago.New(mux, huma.DefaultConfig("test", "1"))
	(&BoxesApiHandler{deps: &deps.Deps{}}).register(huma.NewGroup(a, "/apis/boxes"), testGuard)
}

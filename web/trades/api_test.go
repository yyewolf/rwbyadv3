package trades

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/trades"
	"github.com/yyewolf/rwbyadv3/web/session"
	"github.com/yyewolf/rwbyadv3/web/views"
)

var (
	idSeq   atomic.Int64
	testNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
)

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

type env struct {
	db  *models.DB
	svc *trades.Service
	api humatest.TestAPI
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

	svc := &trades.Service{DB: db, BackpackSize: 10, Now: func() time.Time { return testNow }}
	_, tapi := humatest.New(t, huma.DefaultConfig("test", "1"))
	g := huma.NewGroup(tapi, "/apis/trades")
	(&TradeApiHandler{deps: &deps.Deps{DB: db, Trades: svc}}).register(g, testGuard)
	return &env{db: db, svc: svc, api: tapi}
}

func (e *env) player(t *testing.T, liens int64) *models.Player {
	t.Helper()
	p := models.NewPlayer(strconv.FormatInt(time.Now().UnixNano()+idSeq.Add(1), 10), "api-"+strconv.FormatInt(idSeq.Load(), 10))
	p.Liens = liens
	if err := e.db.Players.Insert(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = e.db.ActivityLaunches.Where(ant.Eq(&models.ActivityLaunches.PlayerID, p.ID)).Delete(ctx)
		_, _ = e.db.Trades.Where(ant.Eq(&models.Trades.InitiatorID, p.ID)).Delete(ctx)
		_, _ = e.db.Trades.Where(ant.Eq(&models.Trades.ReceiverID, p.ID)).Delete(ctx)
		_, _ = e.db.Cards.Where(ant.Eq(&models.Cards.PlayerID, p.ID)).Delete(ctx)
		_, _ = e.db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Delete(ctx)
	})
	return p
}

func (e *env) card(t *testing.T, owner string, available bool) uuid.UUID {
	t.Helper()
	return e.typedCard(t, owner, available, "ruby")
}

// typedCard inserts one card of the given card type for its owner.
func (e *env) typedCard(t *testing.T, owner string, available bool, cardType string) uuid.UUID {
	t.Helper()
	ct := &models.CardType{ID: cardType, Name: cardType, SCategories: "team rwby;huntress"}
	if _, err := e.db.CardTypes.Upsert(t.Context(), ct, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}
	c := &models.Card{
		PlayerID: owner, CardType: cardType, Available: available, Level: 10, IndividualValue: 50,
		Metadata: models.CardMetadata{Location: "inventory"}, OwnedAt: time.Now(),
	}
	c.ExperiencePointsThreshold = c.GetNextLevelXP()
	if err := e.db.Cards.Insert(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	return c.ID
}

// useBadgeCards points the global card library at the four Team RWBY
// members and restores it when the test ends.
func useBadgeCards(t *testing.T) map[string]*cards.Card {
	t.Helper()
	cs := map[string]*cards.Card{
		"ruby":  {ID: "ruby", Name: "Ruby Rose", Categories: []string{"Team RWBY"}},
		"weiss": {ID: "weiss", Name: "Weiss Schnee", Categories: []string{"Team RWBY"}},
		"blake": {ID: "blake", Name: "Blake Belladonna", Categories: []string{"Team RWBY"}},
		"yang":  {ID: "yang", Name: "Yang Xiao Long", Categories: []string{"Team RWBY"}},
	}
	old := cards.Cards
	cards.Cards = cs
	t.Cleanup(func() { cards.Cards = old })
	return cs
}

// call sends a request as player and decodes the answer's data into out.
func (e *env) call(t *testing.T, player, method, path string, body any, out any) int {
	t.Helper()
	args := []any{"X-Test-Player: " + player}
	if body != nil {
		args = append(args, body)
	}
	resp := e.api.Do(method, "/apis/trades"+path, args...)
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

func offerBody(give, get []uuid.UUID, giveLiens, getLiens int64) map[string]any {
	ids := func(in []uuid.UUID) []string {
		out := []string{}
		for _, id := range in {
			out = append(out, id.String())
		}
		return out
	}
	return map[string]any{"give": ids(give), "get": ids(get), "giveLiens": giveLiens, "getLiens": getLiens}
}

func TestCreateAndInbox(t *testing.T) {
	e := newEnv(t)
	a, b := e.player(t, 500), e.player(t, 0)
	mine, theirs := e.card(t, a.ID, true), e.card(t, b.ID, true)

	var created OfferView
	if code := e.call(t, a.ID, "POST", "/"+b.ID, offerBody([]uuid.UUID{mine}, []uuid.UUID{theirs}, 100, 0), &created); code != 200 {
		t.Fatalf("create: %d", code)
	}
	if created.Status != models.TradePending || created.You != "sender" || created.Other.ID != b.ID {
		t.Fatalf("created = %+v", created)
	}

	var inA, inB InboxView
	e.call(t, a.ID, "GET", "/inbox", nil, &inA)
	e.call(t, b.ID, "GET", "/inbox", nil, &inB)
	if inA.Liens != 500 || inB.Liens != 0 {
		t.Fatalf("liens: a=%d b=%d", inA.Liens, inB.Liens)
	}
	if len(inA.Sent) != 1 || len(inA.Received) != 0 || len(inB.Received) != 1 || len(inB.Sent) != 0 {
		t.Fatalf("inboxes: a=%+v b=%+v", inA, inB)
	}
	if inB.Received[0].ID != created.ID || len(inB.History) != 0 {
		t.Fatalf("b inbox = %+v", inB)
	}
}

func TestOfferViewSides(t *testing.T) {
	e := newEnv(t)
	a, b := e.player(t, 500), e.player(t, 500)
	mine, theirs := e.card(t, a.ID, true), e.card(t, b.ID, true)
	tr, err := e.svc.Create(t.Context(), a.ID, b.ID, trades.Offer{Give: []uuid.UUID{mine}, Get: []uuid.UUID{theirs}, GiveLiens: 100, GetLiens: 7})
	if err != nil {
		t.Fatal(err)
	}

	var sv, rv OfferView
	e.call(t, a.ID, "GET", "/offer/"+tr.ID.String(), nil, &sv)
	e.call(t, b.ID, "GET", "/offer/"+tr.ID.String(), nil, &rv)

	if sv.You != "sender" || len(sv.Give) != 1 || sv.Give[0].ID != mine || sv.Get[0].ID != theirs || sv.GiveLiens != 100 || sv.GetLiens != 7 {
		t.Fatalf("sender view = %+v", sv)
	}
	if rv.You != "receiver" || rv.Give[0].ID != theirs || rv.Get[0].ID != mine || rv.GiveLiens != 7 || rv.GetLiens != 100 || rv.Other.ID != a.ID {
		t.Fatalf("receiver view = %+v", rv)
	}
	if got := rv.Actions; len(got) != 3 || got[0] != "accept" || got[1] != "decline" || got[2] != "counter" {
		t.Fatalf("receiver actions = %v", got)
	}
	if got := sv.Actions; len(got) != 1 || got[0] != "cancel" {
		t.Fatalf("sender actions = %v", got)
	}
}

func TestOfferViewExpired(t *testing.T) {
	e := newEnv(t)
	a, b := e.player(t, 0), e.player(t, 0)
	mine := e.card(t, a.ID, true)
	old := &models.Trade{
		InitiatorID: a.ID, ReceiverID: b.ID, OfferCards: []string{mine.String()}, ReceiveCards: []string{},
		Status: models.TradePending, ExpiresAt: testNow.Add(-time.Hour),
	}
	if err := e.db.Trades.Insert(t.Context(), old); err != nil {
		t.Fatal(err)
	}

	for _, who := range []string{a.ID, b.ID} {
		var v OfferView
		if code := e.call(t, who, "GET", "/offer/"+old.ID.String(), nil, &v); code != 200 {
			t.Fatalf("get: %d", code)
		}
		if v.Status != models.TradeExpired || len(v.Actions) != 0 {
			t.Fatalf("view = %+v", v)
		}
	}

	var in InboxView
	e.call(t, b.ID, "GET", "/inbox", nil, &in)
	if len(in.Received) != 0 || len(in.History) != 1 || in.History[0].Status != models.TradeExpired {
		t.Fatalf("inbox = %+v", in)
	}
}

func TestIntentPairRedirect(t *testing.T) {
	e := newEnv(t)
	a, b := e.player(t, 100), e.player(t, 0)
	tr, err := e.svc.Create(t.Context(), a.ID, b.ID, trades.Offer{GiveLiens: 10})
	if err != nil {
		t.Fatal(err)
	}
	launch := func(instance string, target *string) {
		t.Helper()
		if err := e.db.RecordLaunch(t.Context(), &models.ActivityLaunch{
			InstanceID: instance, PlayerID: b.ID, Kind: models.LaunchTrade, TargetID: target, CreatedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	intent := func(instance string) *IntentView {
		t.Helper()
		var got IntentOutput
		e.call(t, b.ID, "GET", "/intent?instance="+instance, nil, &got)
		return got.Intent
	}

	// A target with an open offer lands on that offer, from either side.
	launch("i1", &a.ID)
	if got := intent("i1"); got == nil || got.TradeID == nil || *got.TradeID != tr.ID || got.TargetID != "" {
		t.Fatalf("intent = %+v", got)
	}

	// It is used once.
	if got := intent("i1"); got != nil {
		t.Fatalf("second read = %+v", got)
	}

	// A target without one stays a target; no target is the inbox. Each
	// lands only in the instance it launched.
	c := e.player(t, 0)
	launch("i2", &c.ID)
	launch("i3", nil)
	if got := intent("i4"); got != nil {
		t.Fatalf("intent in an instance nothing launched = %+v", got)
	}
	if got := intent("i2"); got == nil || got.TargetID != c.ID || got.TradeID != nil || got.TargetName != c.Username {
		t.Fatalf("target intent = %+v", got)
	}
	if got := intent("i3"); got == nil || !got.Inbox {
		t.Fatalf("inbox intent = %+v", got)
	}
}

func TestAcceptConflict409(t *testing.T) {
	e := newEnv(t)
	a, b := e.player(t, 100), e.player(t, 0)
	tr, err := e.svc.Create(t.Context(), a.ID, b.ID, trades.Offer{GiveLiens: 10})
	if err != nil {
		t.Fatal(err)
	}
	path := "/offer/" + tr.ID.String()

	if code := e.call(t, b.ID, "POST", path+"/decline", nil, nil); code != 200 {
		t.Fatalf("decline: %d", code)
	}
	var msg string
	if code := e.call(t, b.ID, "POST", path+"/accept", nil, &msg); code != http.StatusConflict {
		t.Fatalf("accept after decline: %d", code)
	}
	if msg != "This offer is no longer open." {
		t.Fatalf("message = %q", msg)
	}
}

func TestStrangerCannotViewOrAct(t *testing.T) {
	e := newEnv(t)
	a, b, c := e.player(t, 100), e.player(t, 0), e.player(t, 0)
	tr, err := e.svc.Create(t.Context(), a.ID, b.ID, trades.Offer{GiveLiens: 10})
	if err != nil {
		t.Fatal(err)
	}
	path := "/offer/" + tr.ID.String()

	if code := e.call(t, c.ID, "GET", path, nil, nil); code != http.StatusForbidden {
		t.Fatalf("view: %d", code)
	}
	for _, act := range []string{"accept", "decline", "cancel"} {
		if code := e.call(t, c.ID, "POST", path+"/"+act, nil, nil); code != http.StatusForbidden {
			t.Fatalf("%s: %d", act, code)
		}
	}
	if code := e.call(t, c.ID, "POST", path+"/counter", offerBody(nil, nil, 5, 0), nil); code != http.StatusForbidden {
		t.Fatalf("counter: %d", code)
	}
	if code := e.call(t, a.ID, "GET", "/offer/"+uuid.New().String(), nil, nil); code != http.StatusNotFound {
		t.Fatalf("unknown offer: %d", code)
	}
}

func TestCreateRejectsSelfAndNonPlayer(t *testing.T) {
	e := newEnv(t)
	a := e.player(t, 100)

	var msg string
	if code := e.call(t, a.ID, "POST", "/"+a.ID, offerBody(nil, nil, 5, 0), &msg); code != 400 || msg != "You cannot trade with yourself." {
		t.Fatalf("self: %d %q", code, msg)
	}
	msg = ""
	if code := e.call(t, a.ID, "POST", "/424242424242", offerBody(nil, nil, 5, 0), &msg); code != 400 || msg != "That player has not started playing yet." {
		t.Fatalf("non-player: %d %q", code, msg)
	}
	msg = ""
	if code := e.call(t, a.ID, "GET", "/cards/424242424242", nil, &msg); code != 400 || msg != "That player has not started playing yet." {
		t.Fatalf("non-player cards: %d %q", code, msg)
	}
}

func TestCounterReturnsNewOffer(t *testing.T) {
	e := newEnv(t)
	a, b := e.player(t, 100), e.player(t, 100)
	tr, err := e.svc.Create(t.Context(), a.ID, b.ID, trades.Offer{GiveLiens: 10})
	if err != nil {
		t.Fatal(err)
	}
	var v OfferView
	if code := e.call(t, b.ID, "POST", "/offer/"+tr.ID.String()+"/counter", offerBody(nil, nil, 20, 0), &v); code != 200 {
		t.Fatalf("counter: %d", code)
	}
	if v.ID == tr.ID || v.You != "sender" || v.GiveLiens != 20 || v.Other.ID != a.ID {
		t.Fatalf("counter view = %+v", v)
	}
}

func TestCardsInOtherOffer(t *testing.T) {
	e := newEnv(t)
	a, b := e.player(t, 0), e.player(t, 0)
	inOffer, free, busy := e.card(t, a.ID, true), e.card(t, a.ID, true), e.card(t, a.ID, false)
	theirs := e.card(t, b.ID, true)
	if _, err := e.svc.Create(t.Context(), a.ID, b.ID, trades.Offer{Give: []uuid.UUID{inOffer}, Get: []uuid.UUID{theirs}}); err != nil {
		t.Fatal(err)
	}

	check := func(cards []*TradeCard, want map[uuid.UUID][2]bool) {
		t.Helper()
		if len(cards) != len(want) {
			t.Fatalf("got %d cards, want %d", len(cards), len(want))
		}
		for _, c := range cards {
			w, ok := want[c.ID]
			if !ok || c.Available != w[0] || c.InOtherOffer != w[1] {
				t.Fatalf("card %s = available %v inOtherOffer %v, want %v", c.ID, c.Available, c.InOtherOffer, w)
			}
		}
	}

	var mine, others []*TradeCard
	e.call(t, a.ID, "GET", "/self/cards", nil, &mine)
	check(mine, map[uuid.UUID][2]bool{inOffer: {true, true}, free: {true, false}, busy: {false, false}})

	// The receiver sees the sender's cards, and their own card is in the offer too.
	e.call(t, b.ID, "GET", "/cards/"+a.ID, nil, &others)
	check(others, map[uuid.UUID][2]bool{inOffer: {true, true}, free: {true, false}, busy: {false, false}})
	mine = nil
	e.call(t, b.ID, "GET", "/self/cards", nil, &mine)
	check(mine, map[uuid.UUID][2]bool{theirs: {true, true}})
}

// TestAcceptReportsNewBadges: the accept answer names the badges the
// accepter newly earned, and a plain read of the offer carries none.
func TestAcceptReportsNewBadges(t *testing.T) {
	e := newEnv(t)
	useBadgeCards(t)
	a, b := e.player(t, 0), e.player(t, 0)
	// Ruby, Weiss and Yang leave Blake as the missing member.
	for _, cardType := range []string{"weiss", "blake", "yang"} {
		e.typedCard(t, b.ID, true, cardType)
	}
	ruby := e.typedCard(t, a.ID, true, "ruby")

	tr, err := e.svc.Create(t.Context(), a.ID, b.ID, trades.Offer{Give: []uuid.UUID{ruby}})
	if err != nil {
		t.Fatal(err)
	}
	path := "/offer/" + tr.ID.String()

	var accepted OfferView
	if code := e.call(t, b.ID, "POST", path+"/accept", nil, &accepted); code != 200 {
		t.Fatalf("accept: %d", code)
	}
	want := []views.BadgeView{{ID: "team-rwby", Name: "RWBY Fan", Emoji: "🌹"}}
	if !slices.Equal(accepted.NewBadges, want) {
		t.Fatalf("newBadges = %+v, want %+v", accepted.NewBadges, want)
	}

	// Only the accept answer carries them: reading the offer does not,
	// and the field is left out of the JSON entirely.
	var plain OfferView
	if code := e.call(t, b.ID, "GET", path, nil, &plain); code != 200 {
		t.Fatalf("get: %d", code)
	}
	if len(plain.NewBadges) != 0 {
		t.Fatalf("get decoded newBadges: %+v", plain.NewBadges)
	}
	resp := e.api.Do("GET", "/apis/trades"+path, "X-Test-Player: "+b.ID)
	if strings.Contains(resp.Body.String(), "newBadges") {
		t.Fatalf("get body carries newBadges: %s", resp.Body.String())
	}
}

// The stdlib mux refuses patterns that overlap without one being more
// specific, and it does so at registration: the production router must take
// all the routes.
func TestRoutesRegisterOnMux(t *testing.T) {
	mux := http.NewServeMux()
	a := humago.New(mux, huma.DefaultConfig("test", "1"))
	(&TradeApiHandler{deps: &deps.Deps{Trades: &trades.Service{}}}).register(huma.NewGroup(a, "/apis/trades"), testGuard)

}

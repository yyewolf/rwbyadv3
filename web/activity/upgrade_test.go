package activity

import (
	"math/rand"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/buffs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/values"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// upgradeNow pins the engine's clock, so a session's deadline is exact.
var upgradeNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

// withUpgradeRNG replaces where the Forge's pushes roll from.
func withUpgradeRNG(rng func() *rand.Rand) Option {
	return func(h *Handler) { h.upgradeRNG = rng }
}

// withUpgradeNow replaces the engine's clock.
func withUpgradeNow(now func() time.Time) Option {
	return func(h *Handler) { h.upgradeNow = now }
}

// zeroSource always rolls 0: every hit chance beats it, so every push hits,
// and every gain factor lands on GainMin.
type zeroSource struct{}

func (zeroSource) Int63() int64 { return 0 }

func (zeroSource) Seed(int64) {}

// forgePlayer is a funded player on a server whose engine always hits, with
// a fixed clock: a new id per test keeps reruns on the same database apart.
func forgePlayer(t *testing.T) (*httptest.Server, *models.DB, string, string) {
	t.Helper()

	loadCards(t)
	id := snowflake.New(time.Now()).String()
	srv, db := newActivityServer(t, values.Dev, fakeOAuth{userID: id},
		withUpgradeRNG(func() *rand.Rand { return rand.New(zeroSource{}) }),
		withUpgradeNow(func() time.Time { return upgradeNow }),
	)
	makePlayer(t, db, id, "forgefan")
	session, err := websession.CreateSession(t.Context(), db, id)
	if err != nil {
		t.Fatal(err)
	}
	return srv, db, id, session
}

// giveLiens tops a player's wallet up.
func giveLiens(t *testing.T, db *models.DB, playerID string, liens int64) {
	t.Helper()
	if _, err := db.Players.Where(ant.Eq(&models.Players.ID, playerID)).
		Update(t.Context(), ant.Set(&models.Players.Liens, liens)); err != nil {
		t.Fatal(err)
	}
}

// liensOf reads a player's balance back from the database.
func liensOf(t *testing.T, db *models.DB, playerID string) int64 {
	t.Helper()
	p, err := db.Players.Find(t.Context(), playerID)
	if err != nil {
		t.Fatal(err)
	}
	return p.Liens
}

// TestUpgradeStateFreshCard: the Forge's opening state of an untouched card
// names it, prices the entry and refuses nothing.
func TestUpgradeStateFreshCard(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	card := giveCard(t, db, id, "ruby")
	giveLiens(t, db, id, 10000)

	state := call[upgradeState](t, srv, http.MethodGet, "/apis/activity/upgrade/"+card.ID.String(), session, "")
	if state.Card.ID != card.ID.String() || state.Card.EV != 0 {
		t.Fatalf("state card = %+v", state.Card)
	}
	if state.EVCenti != 0 || state.Cap != 15 {
		t.Errorf("ev %d cap %d, want 0 and 15", state.EVCenti, state.Cap)
	}
	if state.Fee != 5000 || state.FirstOdds != 0.55 {
		t.Errorf("fee %d odds %v, want 5000 and 0.55", state.Fee, state.FirstOdds)
	}
	if state.Refusal != nil || state.Session != nil || state.StatsBanked != nil {
		t.Errorf("fresh state = %+v", state)
	}
	if state.Liens != 10000 {
		t.Errorf("liens %d, want 10000", state.Liens)
	}
	if state.StatsNow.Health == 0 {
		t.Error("the card has no computed health")
	}
}

// TestUpgradeStartChargesAndOpens: starting with the EV the screen showed
// takes the fee and opens the session.
func TestUpgradeStartChargesAndOpens(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	card := giveCard(t, db, id, "ruby")
	giveLiens(t, db, id, 10000)

	state := call[upgradeState](t, srv, http.MethodPost,
		"/apis/activity/upgrade/"+card.ID.String()+"/start", session, `{"evCenti":0}`)
	if state.Session == nil {
		t.Fatal("no session after start")
	}
	s := state.Session
	if s.CardID != card.ID.String() || s.Pushes != 0 || s.Unbanked != 0 {
		t.Errorf("session = %+v, want a fresh pile on the card", s)
	}
	if s.Fee != 5000 || s.NextOdds != 0.55 {
		t.Errorf("session fee %d odds %v, want 5000 and 0.55", s.Fee, s.NextOdds)
	}
	if want := upgradeNow.Add(10 * time.Minute).UTC().Format(time.RFC3339); s.ExpiresAt != want {
		t.Errorf("expiresAt %q, want %q", s.ExpiresAt, want)
	}
	if got := liensOf(t, db, id); got != 5000 {
		t.Errorf("liens %d after start, want 5000", got)
	}
}

// TestUpgradeStartStalePrice: a start priced by an EV the card has left
// behind is refused and charges nothing.
func TestUpgradeStartStalePrice(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	card := giveCard(t, db, id, "ruby")
	giveLiens(t, db, id, 10000)

	resp, body := callAs(t, srv, http.MethodPost,
		"/apis/activity/upgrade/"+card.ID.String()+"/start", session, `{"evCenti":100}`)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("got %d %s, want 409", resp.StatusCode, body)
	}
	if msg := errorMessage(t, body); msg != "The price changed. Try again." {
		t.Errorf("message %q", msg)
	}
	if got := liensOf(t, db, id); got != 10000 {
		t.Errorf("liens %d after a refused start, want 10000", got)
	}
}

// TestUpgradePushHitThenBank: a hit adds the rolled gain to the pile, and
// banking applies it to the card.
func TestUpgradePushHitThenBank(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	card := giveCard(t, db, id, "ruby")
	giveLiens(t, db, id, 10000)

	started := call[upgradeState](t, srv, http.MethodPost,
		"/apis/activity/upgrade/"+card.ID.String()+"/start", session, `{"evCenti":0}`)

	push := call[upgradePushResult](t, srv, http.MethodPost,
		"/apis/activity/upgrade/session/"+started.Session.ID+"/push", session, `{}`)
	if push.Step != "hit" {
		t.Fatalf("push = %+v, want a hit", push)
	}
	if push.Gained <= 0 || push.Big {
		t.Errorf("push gained %v big %v, want a small positive gain", push.Gained, push.Big)
	}
	if push.State.Session == nil || push.State.Session.Unbanked != push.Gained {
		t.Errorf("push state = %+v, want the pile grown by %v", push.State.Session, push.Gained)
	}

	banked := call[upgradeBankResult](t, srv, http.MethodPost,
		"/apis/activity/upgrade/session/"+started.Session.ID+"/bank", session, `{}`)
	if banked.Banked != push.Gained {
		t.Errorf("banked %v, want %v", banked.Banked, push.Gained)
	}
	if banked.State.Session != nil {
		t.Errorf("banked state session = %+v, want it closed", banked.State.Session)
	}

	got, err := db.Cards.Find(t.Context(), card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.EffortValue != 50 {
		t.Errorf("card EV %d after bank, want 50", got.EffortValue)
	}
}

// TestUpgradeStateOtherSession: with a session open on card A, the Forge on
// card B still names the session on A.
func TestUpgradeStateOtherSession(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	a := giveCard(t, db, id, "ruby")
	b := giveCard(t, db, id, "beowolf")
	giveLiens(t, db, id, 10000)

	call[upgradeState](t, srv, http.MethodPost,
		"/apis/activity/upgrade/"+a.ID.String()+"/start", session, `{"evCenti":0}`)

	state := call[upgradeState](t, srv, http.MethodGet, "/apis/activity/upgrade/"+b.ID.String(), session, "")
	if state.Session == nil || state.Session.CardID != a.ID.String() {
		t.Fatalf("state = %+v, want the open session on A", state.Session)
	}
	if state.Session.CardName == "" {
		t.Error("the session's card has no name")
	}
	if state.EVCenti != 0 || state.Card.ID != b.ID.String() {
		t.Errorf("state card = %+v, want B", state.Card)
	}
}

// TestUpgradePushExpiredBanks: a push on a session that sat past its
// deadline banks the pile instead of rolling.
func TestUpgradePushExpiredBanks(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	card := giveCard(t, db, id, "ruby")
	giveLiens(t, db, id, 10000)

	started := call[upgradeState](t, srv, http.MethodPost,
		"/apis/activity/upgrade/"+card.ID.String()+"/start", session, `{"evCenti":0}`)
	hit := call[upgradePushResult](t, srv, http.MethodPost,
		"/apis/activity/upgrade/session/"+started.Session.ID+"/push", session, `{}`)
	if hit.Step != "hit" {
		t.Fatalf("push = %+v, want a hit", hit)
	}

	// The deadline passed while the screen was open.
	sessionID, err := uuid.Parse(started.Session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CardUpgradeSessions.Where(ant.Eq(&models.CardUpgradeSessions.ID, sessionID)).
		Update(t.Context(), ant.Set(&models.CardUpgradeSessions.ExpiresAt, upgradeNow.Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}

	push := call[upgradePushResult](t, srv, http.MethodPost,
		"/apis/activity/upgrade/session/"+started.Session.ID+"/push", session, `{}`)
	if push.Step != "expired" {
		t.Fatalf("push = %+v, want expired", push)
	}
	if push.Banked != hit.Gained {
		t.Errorf("banked %v, want the pile %v", push.Banked, hit.Gained)
	}
	if push.State.Session != nil {
		t.Errorf("push state session = %+v, want it closed", push.State.Session)
	}
	got, err := db.Cards.Find(t.Context(), card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.EffortValue != 50 {
		t.Errorf("card EV %d after the auto-bank, want 50", got.EffortValue)
	}
}

// TestUpgradeSomeoneElsesSession: another player can neither push nor bank
// a session that is not theirs.
func TestUpgradeSomeoneElsesSession(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	card := giveCard(t, db, id, "ruby")
	giveLiens(t, db, id, 10000)

	started := call[upgradeState](t, srv, http.MethodPost,
		"/apis/activity/upgrade/"+card.ID.String()+"/start", session, `{"evCenti":0}`)

	other := snowflake.New(time.Now()).String()
	makePlayer(t, db, other, "nottheowner")
	otherSession, err := websession.CreateSession(t.Context(), db, other)
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"/apis/activity/upgrade/session/" + started.Session.ID + "/push",
		"/apis/activity/upgrade/session/" + started.Session.ID + "/bank",
	} {
		resp, body := callAs(t, srv, http.MethodPost, path, otherSession, `{}`)
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s: got %d %s, want 403", path, resp.StatusCode, body)
		}
		if msg := errorMessage(t, body); msg != "This isn't your upgrade." {
			t.Errorf("%s: message %q", path, msg)
		}
	}
}

// TestUpgradeStateNotYourCard: the Forge refuses a card the player does not
// own.
func TestUpgradeStateNotYourCard(t *testing.T) {
	srv, db, _, session := forgePlayer(t)
	other := snowflake.New(time.Now()).String()
	makePlayer(t, db, other, "nottheowner")
	card := giveCard(t, db, other, "ruby")

	resp, body := callAs(t, srv, http.MethodGet, "/apis/activity/upgrade/"+card.ID.String(), session, "")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("got %d %s, want 404", resp.StatusCode, body)
	}
}

// giveDust tops a player's Dust up.
func giveDust(t *testing.T, db *models.DB, playerID string, dust int64) {
	t.Helper()
	if _, err := db.Players.Where(ant.Eq(&models.Players.ID, playerID)).
		Update(t.Context(), ant.Set(&models.Players.Dust, dust)); err != nil {
		t.Fatal(err)
	}
}

// dustOf reads a player's Dust balance back from the database.
func dustOf(t *testing.T, db *models.DB, playerID string) int64 {
	t.Helper()
	p, err := db.Players.Find(t.Context(), playerID)
	if err != nil {
		t.Fatal(err)
	}
	return p.Dust
}

// giveBuffs sets a card's buff count, as an earlier buff would have left it.
func giveBuffs(t *testing.T, db *models.DB, cardID uuid.UUID, buffs int) {
	t.Helper()
	if _, err := db.Cards.Where(ant.Eq(&models.Cards.ID, cardID)).
		Update(t.Context(), ant.Set(&models.Cards.Buffs, buffs)); err != nil {
		t.Fatal(err)
	}
}

// TestUpgradeStateBuffs: the Forge's state carries the card's buff
// situation: how many it carries, the next one's price in Dust, the
// player's balance and what one more buff would do to the stats. At the
// cap nothing is promised, and buffing is refused.
func TestUpgradeStateBuffs(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	card := giveCard(t, db, id, "ruby")
	giveBuffs(t, db, card.ID, 1)
	giveDust(t, db, id, 10)

	state := call[upgradeState](t, srv, http.MethodGet, "/apis/activity/upgrade/"+card.ID.String(), session, "")
	if state.Buffs != 1 || state.MaxBuffs != buffs.MaxBuffs {
		t.Errorf("buffs %d max %d, want 1 and %d", state.Buffs, state.MaxBuffs, buffs.MaxBuffs)
	}
	if state.BuffCost == nil || *state.BuffCost != 6 {
		t.Errorf("buffCost %v, want 6", state.BuffCost)
	}
	if state.Dust != 10 {
		t.Errorf("dust %d, want 10", state.Dust)
	}
	if state.StatsBuffed == nil || state.StatsBuffed.Health <= state.StatsNow.Health {
		t.Errorf("statsBuffed %v over statsNow %v, want more health", state.StatsBuffed, state.StatsNow)
	}

	giveBuffs(t, db, card.ID, buffs.MaxBuffs)
	state = call[upgradeState](t, srv, http.MethodGet, "/apis/activity/upgrade/"+card.ID.String(), session, "")
	if state.BuffCost != nil || state.StatsBuffed != nil {
		t.Errorf("capped state = %+v, want no next buff at all", state)
	}

	resp, body := callAs(t, srv, http.MethodPost,
		"/apis/activity/upgrade/"+card.ID.String()+"/buff", session, `{"expectedBuffs":3}`)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("buff at the cap: got %d %s, want 409", resp.StatusCode, body)
	}
	if msg := errorMessage(t, body); msg != "This card is fully buffed." {
		t.Errorf("message %q", msg)
	}
}

// TestUpgradeBuffApplies: a buff takes its price out of the Dust and answers
// the Forge's state after it.
func TestUpgradeBuffApplies(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	card := giveCard(t, db, id, "ruby")
	giveBuffs(t, db, card.ID, 1)
	giveDust(t, db, id, 10)

	state := call[upgradeState](t, srv, http.MethodPost,
		"/apis/activity/upgrade/"+card.ID.String()+"/buff", session, `{"expectedBuffs":1}`)
	if state.Buffs != 2 {
		t.Errorf("buffs %d after the buff, want 2", state.Buffs)
	}
	if state.Dust != 4 {
		t.Errorf("dust %d after the buff, want 4", state.Dust)
	}
	if state.BuffCost == nil || *state.BuffCost != 10 {
		t.Errorf("buffCost %v, want 10 for the next one", state.BuffCost)
	}
	if got := dustOf(t, db, id); got != 4 {
		t.Errorf("balance %d after the buff, want 4", got)
	}
	got, err := db.Cards.Find(t.Context(), card.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Buffs != 2 {
		t.Errorf("card buffs %d after the buff, want 2", got.Buffs)
	}
}

// TestUpgradeBuffStale: a confirm drawn at another buff count charges
// nothing and asks for a fresh look.
func TestUpgradeBuffStale(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	card := giveCard(t, db, id, "ruby")
	giveBuffs(t, db, card.ID, 1)
	giveDust(t, db, id, 10)

	resp, body := callAs(t, srv, http.MethodPost,
		"/apis/activity/upgrade/"+card.ID.String()+"/buff", session, `{"expectedBuffs":0}`)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("got %d %s, want 409", resp.StatusCode, body)
	}
	if msg := errorMessage(t, body); msg != "This card changed, look again before buffing." {
		t.Errorf("message %q", msg)
	}
	if got := dustOf(t, db, id); got != 10 {
		t.Errorf("dust %d after a refused buff, want 10", got)
	}
}

// TestUpgradeBuffShortBalance: a player who cannot pay the next buff's
// price is refused with the wallet's sentence, and nothing changes.
func TestUpgradeBuffShortBalance(t *testing.T) {
	srv, db, id, session := forgePlayer(t)
	card := giveCard(t, db, id, "ruby")
	giveDust(t, db, id, 2)

	resp, body := callAs(t, srv, http.MethodPost,
		"/apis/activity/upgrade/"+card.ID.String()+"/buff", session, `{"expectedBuffs":0}`)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("got %d %s, want 409", resp.StatusCode, body)
	}
	if msg := errorMessage(t, body); msg != "You don't have enough Dust crystals." {
		t.Errorf("message %q", msg)
	}
	if got := dustOf(t, db, id); got != 2 {
		t.Errorf("dust %d after a refused buff, want 2", got)
	}
}

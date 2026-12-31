package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

func (p *panel) account(t *testing.T) accountView {
	t.Helper()
	var view accountView
	p.read(t, "/players/"+p.player+"/account", &view)
	return view
}

// TestLimits: the daily counters and the dungeon runs come back, each alone.
func TestLimits(t *testing.T) {
	p := newPanel(t)
	if got := p.account(t); got.DungeonsLeft != models.MaxDungeons {
		t.Errorf("a player without limits has %d runs left", got.DungeonsLeft)
	}
	if err := p.db.PlayerLimits.Insert(t.Context(), &models.PlayerLimit{
		PlayerID: p.player, DungeonsLeft: 0, DungeonsResetAt: time.Now().Add(time.Hour),
		DuelsRewardedToday: 1, GrimmRewardedToday: 2, ArenasRewardedToday: 3, ChatXPRewardedToday: 4, BoxDropsToday: 5,
	}); err != nil {
		t.Fatal(err)
	}
	if got := p.account(t); got.Today != (rewardsToday{Duels: 1, Grimm: 2, Arenas: 3, Chat: 4, Drops: 5}) {
		t.Errorf("today = %+v", got.Today)
	}

	p.must(t, "limits/reset", map[string]any{})
	if got := p.account(t); got.Today != (rewardsToday{}) || got.DungeonsLeft != 0 {
		t.Errorf("after the reset: %+v", got)
	}
	p.must(t, "dungeons/refill", map[string]any{})
	if got := p.account(t); got.DungeonsLeft != models.MaxDungeons {
		t.Errorf("%d runs after the refill", got.DungeonsLeft)
	}
	p.refused(t, "dungeons/refill", "already has all", map[string]any{})
}

func TestBackpackAndBoost(t *testing.T) {
	p := newPanel(t)
	p.must(t, "backpack", map[string]any{"level": 4})
	p.refused(t, "backpack", "Nothing changed", map[string]any{"level": 4})
	p.refused(t, "backpack", "between 1", map[string]any{"level": 0})
	if got := p.account(t); got.BackpackLevel != 4 {
		t.Errorf("backpack level %d, want 4", got.BackpackLevel)
	}

	p.refused(t, "boost", "no XP boost", map[string]any{"hours": 0})
	p.must(t, "boost", map[string]any{"hours": 2})
	p.must(t, "boost", map[string]any{"hours": 3})
	got := p.account(t).XPBoostUntil
	if got == nil || time.Until(*got).Round(time.Minute) != 5*time.Hour {
		t.Errorf("boost until %v, want in 5 hours", got)
	}
	p.must(t, "boost", map[string]any{"hours": 0})
	if got := p.account(t).XPBoostUntil; got != nil {
		t.Errorf("boost until %v after it was ended", got)
	}
}

// TestSuspend: a suspended player's session opens nothing until they are let
// back in, and admins cannot shut each other out.
func TestSuspend(t *testing.T) {
	p := newPanel(t)
	// Any page behind the login: an admin's, so a player who may log in gets
	// the refusal about admins, not the one about the suspension.
	visit := func() string {
		sid, err := websession.CreateSession(t.Context(), p.db, p.player)
		if err != nil {
			t.Fatal(err)
		}
		resp := p.api.Get("/apis/admin/options", "Authorization: Bearer "+sid)
		if resp.Code != http.StatusForbidden {
			t.Fatalf("a player reads the options = %d", resp.Code)
		}
		return resp.Body.String()
	}

	p.must(t, "suspend", map[string]any{"days": 3, "reason": "alt farming"})
	if body := visit(); !strings.Contains(body, "suspended until") {
		t.Errorf("a suspended player gets %s", body)
	}
	if got := p.account(t); !got.Suspended || got.SuspendedUntil == nil {
		t.Errorf("account = %+v, want suspended with an end", got)
	}
	p.must(t, "suspend", map[string]any{"days": 0})
	if body := visit(); !strings.Contains(body, "account is suspended.") {
		t.Errorf("a player suspended for good gets %s", body)
	}
	if got := p.account(t); !got.Suspended || got.SuspendedUntil != nil {
		t.Errorf("account = %+v, want suspended without an end", got)
	}

	p.must(t, "unsuspend", map[string]any{})
	if body := visit(); strings.Contains(body, "suspended") {
		t.Errorf("a player let back in gets %s", body)
	}
	p.refused(t, "unsuspend", "not suspended", map[string]any{})
	p.refused(t, "suspend", "lasts 1 to", map[string]any{"days": -1})
	if code, msg := p.give(t, p.adminID, p.adminID, "suspend", map[string]any{"days": 1}); code != http.StatusBadRequest {
		t.Errorf("suspending an admin = %d %q", code, msg)
	}

	// An end in the past is no suspension.
	past := time.Now().Add(-time.Minute)
	if err := p.db.UpdatePlayer(t.Context(), p.player, ant.Set(&models.Players.SuspendedUntil, &past)); err != nil {
		t.Fatal(err)
	}
	if body := visit(); strings.Contains(body, "suspended") || p.account(t).Suspended {
		t.Errorf("an ended suspension still holds: %s", body)
	}
}

// TestCancelSales: the player gets the card back and the action is recorded
// with the sale; somebody else's sale is out of reach.
func TestCancelSales(t *testing.T) {
	p := newPanel(t)
	ctx := t.Context()
	for range 2 {
		p.must(t, "cards", map[string]any{"type": "ruby", "level": 1, "rarity": 0, "iv": 50, "ev": 0, "buffs": 0})
	}
	owned, seller := p.cards(t), p.load(t)
	listing, err := p.market.List(ctx, seller, owned[0], 300)
	if err != nil {
		t.Fatal(err)
	}
	auction, err := p.market.StartAuction(ctx, seller, owned[1], time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}

	got := p.account(t)
	if len(got.Listings) != 1 || got.Listings[0].Price != 300 || got.Listings[0].Name != "Ruby Rose" ||
		len(got.Auctions) != 1 || got.Auctions[0].EndsAt == nil {
		t.Fatalf("on the market: %+v and %+v", got.Listings, got.Auctions)
	}

	for _, path := range []string{"listings/" + listing.ID.String() + "/cancel", "auctions/" + auction.ID.String() + "/cancel"} {
		if code, _ := p.give(t, p.adminID, p.adminID, path, map[string]any{}); code != http.StatusBadRequest {
			t.Errorf("%s through the wrong player = %d, want 400", path, code)
		}
		p.must(t, path, map[string]any{"reason": "price abuse"})
		if code, _ := p.give(t, p.adminID, p.player, path, map[string]any{}); code != http.StatusBadRequest {
			t.Errorf("%s twice = %d, want 400", path, code)
		}
	}
	for _, card := range p.cards(t) {
		if !card.Available {
			t.Errorf("card %s is still on the market", card.ID)
		}
	}
	recorded := map[string]string{}
	for _, ev := range p.events(t, ledger.KindAdminOther) {
		if ev.RefID != nil {
			recorded[ev.Data["what"].(string)] = *ev.RefID
		}
	}
	if recorded["cancel_listing"] != listing.ID.String() || recorded["cancel_auction"] != auction.ID.String() {
		t.Errorf("recorded %v", recorded)
	}
}

// TestGiveEveryone queues one job per gift, whatever the clicks.
func TestGiveEveryone(t *testing.T) {
	p := newPanel(t)
	var to recipients
	p.read(t, "/everyone?activeDays=0", &to)
	if to.Players < 2 {
		t.Errorf("%d players would get it, want at least these two", to.Players)
	}

	post := func(as string, body map[string]any) (int, string) {
		sid, err := websession.CreateSession(t.Context(), p.db, as)
		if err != nil {
			t.Fatal(err)
		}
		resp := p.api.Post("/apis/admin/everyone", body, "Authorization: Bearer "+sid)
		return resp.Code, resp.Body.String()
	}
	gift := map[string]any{"id": to.ID, "what": "liens", "amount": 100, "reason": "outage"}
	if code, _ := post(p.player, gift); code != http.StatusForbidden {
		t.Errorf("a player gives to everyone = %d, want 403", code)
	}
	if code, body := post(p.adminID, gift); code != http.StatusOK {
		t.Fatalf("give = %d %s", code, body)
	}
	if code, body := post(p.adminID, gift); code != http.StatusBadRequest || !strings.Contains(body, "already on its way") {
		t.Errorf("the same gift again = %d %s", code, body)
	}

	for want, change := range map[string]map[string]any{
		"between 1 and":    {"amount": 1_000_001},
		"cannot be given":  {"what": "xp"},
		"Unknown box type": {"what": "boxes", "amount": 1},
		"at least 2":       {"what": "boxes", "amount": 1, "type": "special", "set": "Solo"},
	} {
		body := map[string]any{"id": "7b0e6a52-6a8e-4c3e-9a53-0a3f6f0f3a11", "what": "liens", "amount": 1}
		for k, v := range change {
			body[k] = v
		}
		if code, msg := post(p.adminID, body); code != http.StatusBadRequest || !strings.Contains(msg, want) {
			t.Errorf("%v = %d %s, want 400 with %q", change, code, msg, want)
		}
	}

	rows, err := p.db.Events.Where(ant.Eq(&models.Events.RefID, &to.ID)).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].PlayerID != p.adminID || rows[0].Data["reason"] != "outage" {
		out, _ := json.Marshal(rows)
		t.Errorf("recorded %s, want the admin's one row", out)
	}
}

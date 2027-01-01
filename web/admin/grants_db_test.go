package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/admin"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/market"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
	"github.com/yyewolf/rwbyadv3/web/auth"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// panel is the grants API over the test database, with one admin and one
// player who begins with nothing.
type panel struct {
	pool    *pgxpool.Pool
	db      *models.DB
	market  *market.Service
	api     humatest.TestAPI
	adminID string
	player  string
}

func newPanel(t *testing.T) *panel {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := models.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	queue, _, err := jobs.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	previous := cards.Cards
	t.Cleanup(func() { cards.Cards = previous })
	cards.Cards = map[string]*cards.Card{
		"ruby":         {ID: "ruby", Name: "Ruby Rose", Categories: []string{"Team RWBY", "Solo"}},
		"weiss-schnee": {ID: "weiss-schnee", Name: "Weiss Schnee", Categories: []string{"Team RWBY"}},
	}

	for id, card := range cards.Cards {
		if _, err := db.CardTypes.Upsert(ctx, &models.CardType{ID: id, Name: card.Name}, ant.OnConflict(&models.CardTypes.ID).DoNothing()); err != nil {
			t.Fatal(err)
		}
	}

	// The database is shared: ids of this run only.
	run := time.Now().UnixNano()
	p := &panel{pool: pool, db: db, adminID: fmt.Sprintf("%d1", run), player: fmt.Sprintf("%d2", run)}
	for id, name := range map[string]string{p.adminID: "the-admin", p.player: "ruby-fan"} {
		if err := db.Players.Insert(ctx, models.NewPlayer(id, name)); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			ctx := context.Background()
			// No bot may ever run what these tests queued: a gift would
			// pay everybody.
			_, _ = pool.Exec(ctx, `DELETE FROM river_job WHERE args::text LIKE '%' || $1 || '%' OR kind = 'admin_gift'`, id)
			_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, id)).Delete(ctx)
			_, _ = db.Listings.Where(ant.Eq(&models.Listings.PlayerID, id)).Delete(ctx)
			_, _ = db.Auctions.Where(ant.Eq(&models.Auctions.PlayerID, id)).Delete(ctx)
			_, _ = db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, id)).Delete(ctx)
			_, _ = db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, id)).Delete(ctx)
			_, _ = db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, id)).Delete(ctx)
			_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, id)).Delete(ctx)
			_, _ = db.Trades.Where(ant.Eq(&models.Trades.InitiatorID, id)).Delete(ctx)
			_, _ = db.CardUpgradeSessions.Where(ant.Eq(&models.CardUpgradeSessions.PlayerID, id)).Delete(ctx)
			_, _ = db.Veterans.Where(ant.Eq(&models.Veterans.DiscordID, id)).Delete(ctx)
			_, _ = db.Cookies.Where(ant.Eq(&models.Cookies.PlayerID, id)).Delete(ctx)
			_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(ctx)
		})
	}

	cfg := &env.Config{AdminIDs: []string{p.adminID}}
	cfg.App.BackpackSize = 20
	d := &deps.Deps{Config: cfg, DB: db, Jobs: queue}
	d.Market = market.New(market.Deps{DB: db, Jobs: queue, Events: events.New(), Config: cfg})
	auth.NewAuthHandler(d, http.NewServeMux())
	_, p.api = humatest.New(t, huma.DefaultConfig("test", "1"))
	NewHandler(d, p.api)
	p.market = d.Market
	return p
}

// give posts one grant as a player ("" is logged out) and returns the
// status with the message of the answer, whichever way it went.
func (p *panel) give(t *testing.T, as, target, what string, body map[string]any, headers ...any) (int, string) {
	t.Helper()

	args := append([]any{body}, headers...)
	if as != "" {
		sid, err := websession.CreateSession(t.Context(), p.db, as)
		if err != nil {
			t.Fatal(err)
		}
		args = append(args, "Authorization: Bearer "+sid)
	}
	resp := p.api.Post("/apis/admin/players/"+target+"/"+what, args...)

	var out struct {
		Data struct {
			Message string `json:"message"`
		} `json:"data"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %v: %s", what, err, resp.Body)
	}
	return resp.Code, out.Data.Message + out.Error.Message
}

func (p *panel) load(t *testing.T) *models.Player {
	t.Helper()
	player, err := p.db.Players.Where(ant.Eq(&models.Players.ID, p.player)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return player
}

func (p *panel) events(t *testing.T, kind ledger.Kind) []*models.Event {
	t.Helper()
	rows, err := p.db.Events.Where(
		ant.Eq(&models.Events.PlayerID, p.player), ant.Eq(&models.Events.Kind, string(kind)),
	).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func (p *panel) boxes(t *testing.T) []*models.LootBox {
	t.Helper()
	rows, err := p.db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, p.player)).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// TestOnlyAdminsGive: nobody but an admin, on the site itself, moves
// anything.
func TestOnlyAdminsGive(t *testing.T) {
	p := newPanel(t)
	start := p.load(t)

	card := "/" + uuid.New().String()
	for what, body := range map[string]map[string]any{
		"liens":                       {"amount": 5},
		"dust":                        {"amount": 5},
		"xp":                          {"amount": 5},
		"boxes":                       {"amount": 5, "type": "classic"},
		"badges":                      {"badge": "veteran"},
		"veteran-pack":                {},
		"take/liens":                  {"amount": 5},
		"take/dust":                   {"amount": 5},
		"take/boxes":                  {"amount": 5, "type": "classic"},
		"take/badges":                 {"badge": "veteran"},
		"cards":                       {"type": "ruby", "level": 1, "rarity": 0, "iv": 1, "ev": 0, "buffs": 0},
		"cards" + card:                {"level": 5},
		"cards" + card + "/remove":    {},
		"limits/reset":                {},
		"dungeons/refill":             {},
		"backpack":                    {"level": 5},
		"boost":                       {"hours": 5},
		"suspend":                     {"days": 5},
		"unsuspend":                   {},
		"listings" + card + "/cancel": {},
		"auctions" + card + "/cancel": {},
	} {
		if code, _ := p.give(t, "", p.player, what, body); code != http.StatusUnauthorized {
			t.Errorf("logged out %s = %d, want 401", what, code)
		}
		if code, _ := p.give(t, p.player, p.player, what, body); code != http.StatusForbidden {
			t.Errorf("a player's %s = %d, want 403", what, code)
		}
		for _, site := range []string{"same-site", "cross-site"} {
			if code, _ := p.give(t, p.adminID, p.player, what, body, "Sec-Fetch-Site: "+site); code != http.StatusForbidden {
				t.Errorf("%s from %s = %d, want 403", what, site, code)
			}
		}
	}

	sid, err := websession.CreateSession(t.Context(), p.db, p.player)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/options", "/card-stats", "/players/" + p.player + "/cards", "/players/" + p.player + "/boxes", "/players/" + p.player + "/account", "/everyone"} {
		if code := p.api.Get("/apis/admin"+path, "Authorization: Bearer "+sid).Code; code != http.StatusForbidden {
			t.Errorf("a player reads %s = %d, want 403", path, code)
		}
	}

	got := p.load(t)
	if got.Liens != start.Liens || got.Dust != start.Dust || got.Level != start.Level || got.ExperiencePoints != start.ExperiencePoints {
		t.Errorf("a refused grant changed the player: %+v", got)
	}
	if n := len(p.boxes(t)); n != 0 {
		t.Errorf("a refused grant gave %d boxes", n)
	}
}

// TestGiveMoney: the wallet moves, and the ledger names the admin on both
// the money row and the action's.
func TestGiveMoney(t *testing.T) {
	p := newPanel(t)
	start := p.load(t)

	if code, msg := p.give(t, p.adminID, p.player, "liens", map[string]any{"amount": 500}, "Sec-Fetch-Site: same-origin"); code != http.StatusOK || msg != "Gave 500 liens to ruby-fan." {
		t.Fatalf("liens = %d %q", code, msg)
	}
	if code, msg := p.give(t, p.adminID, p.player, "dust", map[string]any{"amount": 7}); code != http.StatusOK {
		t.Fatalf("dust = %d %q", code, msg)
	}

	got := p.load(t)
	if got.Liens != start.Liens+500 || got.Dust != start.Dust+7 {
		t.Errorf("liens %d dust %d, want %d and %d", got.Liens, got.Dust, start.Liens+500, start.Dust+7)
	}
	for _, kind := range []ledger.Kind{ledger.KindLiensChange, ledger.KindAdminGiveLiens, ledger.KindDustChange, ledger.KindAdminGiveDust} {
		rows := p.events(t, kind)
		if len(rows) != 1 || rows[0].OtherPlayerID == nil || *rows[0].OtherPlayerID != p.adminID {
			t.Errorf("%s: %d rows, want one naming the admin", kind, len(rows))
		}
	}
}

// TestGiveXP: experience goes through the levels.
func TestGiveXP(t *testing.T) {
	p := newPanel(t)
	want := p.load(t)
	want.GiveXP(5000)

	if code, msg := p.give(t, p.adminID, p.player, "xp", map[string]any{"amount": 5000}); code != http.StatusOK {
		t.Fatalf("xp = %d %q", code, msg)
	}
	got := p.load(t)
	if got.Level != want.Level || got.ExperiencePoints != want.ExperiencePoints || got.ExperiencePointsThreshold != want.ExperiencePointsThreshold {
		t.Errorf("level %d xp %d/%d, want %d %d/%d", got.Level, got.ExperiencePoints, got.ExperiencePointsThreshold,
			want.Level, want.ExperiencePoints, want.ExperiencePointsThreshold)
	}
	if n := len(p.events(t, ledger.KindAdminOther)); n != 1 {
		t.Errorf("%d admin.other rows, want 1", n)
	}
}

// TestGiveBoxes: each box is a row with its own box.given, and only special
// boxes carry a card or a set.
func TestGiveBoxes(t *testing.T) {
	p := newPanel(t)

	for _, body := range []map[string]any{
		{"type": "rare", "amount": 3},
		{"type": "special", "amount": 2, "card": "ruby"},
		{"type": "special", "amount": 1, "set": "Team RWBY"},
	} {
		if code, msg := p.give(t, p.adminID, p.player, "boxes", body); code != http.StatusOK {
			t.Fatalf("%v = %d %q", body, code, msg)
		}
	}

	var rare, card, set int
	for _, box := range p.boxes(t) {
		switch {
		case box.Type == models.LootBoxRare:
			rare++
		case box.CardTypeID != nil && *box.CardTypeID == "ruby":
			card++
		case box.SetID != nil && *box.SetID == "Team RWBY":
			set++
		}
	}
	if rare != 3 || card != 2 || set != 1 {
		t.Errorf("rare %d, card %d, set %d, want 3, 2 and 1", rare, card, set)
	}
	if n := len(p.events(t, ledger.KindBoxGiven)); n != 6 {
		t.Errorf("%d box.given rows, want 6", n)
	}
	if n := len(p.events(t, ledger.KindAdminGiveBox)); n != 3 {
		t.Errorf("%d admin.give_box rows, want 3", n)
	}
}

// gifts are the bodies of the DMs queued for the player.
func (p *panel) gifts(t *testing.T) []string {
	t.Helper()
	rows, err := p.pool.Query(t.Context(),
		`SELECT args->'message'->'embeds'->0->>'description' FROM river_job
		WHERE kind = 'send_dm' AND args->>'player_id' = $1 AND args->>'category' = 'gifts' ORDER BY id`, p.player)
	if err != nil {
		t.Fatal(err)
	}
	texts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return texts
}

// TestTellThePlayer: a gift is silent unless the admin asks for a DM, the DM
// carries the note and never the reason, and a refused gift sends nothing.
func TestTellThePlayer(t *testing.T) {
	p := newPanel(t)

	p.must(t, "liens", map[string]any{"amount": 5, "note": "not sent"})
	p.refused(t, "liens", "between 1 and", map[string]any{"amount": 0, "tell": true})
	p.refused(t, "liens", "under 500", map[string]any{"amount": 5, "tell": true, "note": strings.Repeat("é", 501)})
	if got := p.gifts(t); len(got) != 0 {
		t.Fatalf("sent %q, want nothing", got)
	}

	card := map[string]any{"type": "ruby", "level": 10, "rarity": 5, "iv": 50, "ev": 0, "buffs": 0, "tell": true}
	p.must(t, "boxes", map[string]any{"type": "special", "amount": 1, "set": "Team RWBY", "tell": true, "note": " Welcome! ", "reason": "secret"})
	p.must(t, "boxes", map[string]any{"type": "special", "amount": 2, "card": "ruby", "tell": true})
	p.must(t, "liens", map[string]any{"amount": 500, "tell": true})
	p.must(t, "dust", map[string]any{"amount": 7, "tell": true})
	p.must(t, "xp", map[string]any{"amount": 9, "tell": true})
	p.must(t, "badges", map[string]any{"badge": "veteran", "tell": true})
	p.must(t, "cards", card)
	want := []string{
		"**1 special box (Team RWBY)**\n\nWelcome!\n\nOpen it with `/open`.",
		"**2 special boxes (Ruby Rose)**\n\nOpen them with `/open`.",
		"**500Ⱡ**",
		"**7 Dust crystals**",
		"**9 XP**",
		"**🎖️ Veteran badge**",
		"**Ruby Rose (level 10)**",
	}
	if got := p.gifts(t); !slices.Equal(got, want) {
		t.Errorf("sent %q, want %q", got, want)
	}

	var told int
	for _, ev := range p.events(t, ledger.KindAdminGiveBox) {
		if ev.Data["told"] == true {
			told++
		}
	}
	if told != 2 {
		t.Errorf("%d rows say the player was told, want 2", told)
	}
}

// TestRefusedGrants: a grant that makes no sense says why and leaves no row
// behind, not even its admin one.
func TestRefusedGrants(t *testing.T) {
	p := newPanel(t)

	for _, tc := range []struct {
		what, wantMsg string
		body          map[string]any
	}{
		{"liens", "between 1 and", map[string]any{"amount": 0}},
		{"liens", "between 1 and", map[string]any{"amount": -5}},
		{"dust", "between 1 and", map[string]any{"amount": 1_000_000_001}},
		{"xp", "between 1 and", map[string]any{"amount": 1_000_000_001}},
		{"boxes", "between 1 and 100", map[string]any{"type": "classic", "amount": 101}},
		{"boxes", "Unknown box type", map[string]any{"type": "mythic", "amount": 1}},
		{"boxes", "Only special boxes", map[string]any{"type": "rare", "amount": 1, "card": "ruby"}},
		{"boxes", "not both", map[string]any{"type": "special", "amount": 1, "card": "ruby", "set": "Team RWBY"}},
		{"boxes", "Unknown card", map[string]any{"type": "special", "amount": 1, "card": "nobody"}},
		{"boxes", "at least 2 characters", map[string]any{"type": "special", "amount": 1, "set": "Solo"}},
		{"badges", "Unknown badge", map[string]any{"badge": "gone"}},
		{"badges", "earned by playing", map[string]any{"badge": "team-rwby"}},
	} {
		code, msg := p.give(t, p.adminID, p.player, tc.what, tc.body)
		if code != http.StatusBadRequest || !strings.Contains(msg, tc.wantMsg) {
			t.Errorf("%s %v = %d %q, want 400 with %q", tc.what, tc.body, code, msg, tc.wantMsg)
		}
	}
	if n := len(p.boxes(t)); n != 0 {
		t.Errorf("refused grants gave %d boxes", n)
	}
	if n := len(p.events(t, ledger.KindAdminGiveBox)); n != 0 {
		t.Errorf("refused grants left %d admin rows", n)
	}

	if code, _ := p.give(t, p.adminID, "404", "liens", map[string]any{"amount": 1}); code != http.StatusNotFound {
		t.Errorf("an unknown player = %d, want 404", code)
	}
}

// TestGiveBadge: a badge is given once; the second time says so.
func TestGiveBadge(t *testing.T) {
	p := newPanel(t)
	body := map[string]any{"badge": "veteran"}

	if code, msg := p.give(t, p.adminID, p.player, "badges", body); code != http.StatusOK {
		t.Fatalf("badge = %d %q", code, msg)
	}
	if code, msg := p.give(t, p.adminID, p.player, "badges", body); code != http.StatusBadRequest || !strings.Contains(msg, "already has") {
		t.Errorf("the second badge = %d %q, want 400", code, msg)
	}
	if n := len(p.events(t, ledger.KindAdminOther)); n != 1 {
		t.Errorf("%d admin.other rows, want 1", n)
	}
}

// must runs an action that has to succeed.
func (p *panel) must(t *testing.T, what string, body map[string]any) {
	t.Helper()
	if code, msg := p.give(t, p.adminID, p.player, what, body); code != http.StatusOK {
		t.Fatalf("%s %v = %d %q", what, body, code, msg)
	}
}

// refused runs an action that has to say why it does nothing.
func (p *panel) refused(t *testing.T, what, wantMsg string, body map[string]any) {
	t.Helper()
	if code, msg := p.give(t, p.adminID, p.player, what, body); code != http.StatusBadRequest || !strings.Contains(msg, wantMsg) {
		t.Errorf("%s %v = %d %q, want 400 with %q", what, body, code, msg, wantMsg)
	}
}

// read decodes the data of one of the panel's GETs.
func (p *panel) read(t *testing.T, path string, out any) {
	t.Helper()
	sid, err := websession.CreateSession(t.Context(), p.db, p.adminID)
	if err != nil {
		t.Fatal(err)
	}
	resp := p.api.Get("/apis/admin"+path, "Authorization: Bearer "+sid)
	if err := json.Unmarshal(resp.Body.Bytes(), &struct{ Data any }{out}); err != nil || resp.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s (%v)", path, resp.Code, resp.Body, err)
	}
}

func (p *panel) cards(t *testing.T) []*models.Card {
	t.Helper()
	rows, err := p.db.PlayerCards(p.player).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// TestTakeBack: a grant is undone to the coin, and nothing goes below zero.
func TestTakeBack(t *testing.T) {
	p := newPanel(t)
	start := p.load(t)

	p.must(t, "liens", map[string]any{"amount": 500})
	p.must(t, "take/liens", map[string]any{"amount": 500, "reason": "  wrong player "})
	p.must(t, "dust", map[string]any{"amount": 7})
	p.must(t, "take/dust", map[string]any{"amount": 7})
	p.refused(t, "take/liens", "only has", map[string]any{"amount": start.Liens + 1})
	p.refused(t, "take/dust", "only has", map[string]any{"amount": start.Dust + 1})

	got := p.load(t)
	if got.Liens != start.Liens || got.Dust != start.Dust {
		t.Errorf("liens %d dust %d, want %d and %d", got.Liens, got.Dust, start.Liens, start.Dust)
	}
	var sum int64
	for _, ev := range p.events(t, ledger.KindLiensChange) {
		sum += ev.LiensDelta
	}
	if sum != 0 {
		t.Errorf("the ledger sums to %d liens, want 0", sum)
	}
	var reasons int
	for _, ev := range p.events(t, ledger.KindAdminOther) {
		if ev.Data["reason"] == "wrong player" {
			reasons++
		}
	}
	if reasons != 1 {
		t.Errorf("%d rows carry the trimmed reason, want 1", reasons)
	}
	p.refused(t, "liens", "under 200", map[string]any{"amount": 1, "reason": strings.Repeat("é", 201)})

	p.must(t, "badges", map[string]any{"badge": "developer"})
	p.must(t, "take/badges", map[string]any{"badge": "developer"})
	p.refused(t, "take/badges", "does not have", map[string]any{"badge": "developer"})
}

// TestTakeBoxes: only boxes of the very kind go, all of them or none.
func TestTakeBoxes(t *testing.T) {
	p := newPanel(t)
	p.must(t, "boxes", map[string]any{"type": "special", "amount": 2})
	p.must(t, "boxes", map[string]any{"type": "special", "amount": 2, "card": "ruby"})

	p.refused(t, "take/boxes", "only has 2", map[string]any{"type": "special", "amount": 3, "card": "ruby"})
	p.must(t, "take/boxes", map[string]any{"type": "special", "amount": 1, "card": "ruby"})

	var shelf []struct {
		Type, Card, Set string
		Amount          int
	}
	p.read(t, "/players/"+p.player+"/boxes", &shelf)
	counts := map[string]int{}
	for _, b := range shelf {
		counts[b.Card] = b.Amount
	}
	if len(shelf) != 2 || counts[""] != 2 || counts["ruby"] != 1 {
		t.Errorf("shelf = %+v, want 2 plain special boxes and 1 for ruby", shelf)
	}
}

// TestVeteranPack: the pack is given once by hand, a second time only on
// purpose, and an imported player keeps their team.
func TestVeteranPack(t *testing.T) {
	p := newPanel(t)
	start := p.load(t)

	// The badge alone brings nothing, and does not use the pack up.
	p.must(t, "badges", map[string]any{"badge": "veteran"})
	if got := p.load(t); got.Liens != start.Liens || len(p.boxes(t)) != 0 {
		t.Error("the veteran badge gave more than the badge")
	}

	const boxes = 1 + veterans.PackRare + veterans.PackClassic
	p.must(t, "veteran-pack", map[string]any{})
	if got := p.load(t); got.Liens != start.Liens+veterans.PackLiens || len(p.boxes(t)) != boxes {
		t.Errorf("liens %d and %d boxes, want one pack", got.Liens, len(p.boxes(t)))
	}
	p.refused(t, "veteran-pack", "already received", map[string]any{})
	p.refused(t, "veteran-pack", "no box of this team", map[string]any{"set": "Solo"})
	p.must(t, "veteran-pack", map[string]any{"again": true})
	if got := p.load(t); got.Liens != start.Liens+2*veterans.PackLiens || len(p.boxes(t)) != 2*boxes {
		t.Errorf("liens %d and %d boxes, want two packs", got.Liens, len(p.boxes(t)))
	}

	// The job finds nothing left to claim.
	if err := p.db.Tx(t.Context(), func(tx *models.DB) error {
		claimed, err := veterans.Claim(t.Context(), tx, p.player, cards.Cards, time.Now())
		if claimed != nil {
			t.Error("the pack could be claimed on top")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if code, _ := p.give(t, p.adminID, "404", "veteran-pack", map[string]any{}); code != http.StatusNotFound {
		t.Errorf("an unknown player = %d, want 404", code)
	}
}

// TestVeteranPackOnce: a double click gives one pack.
func TestVeteranPackOnce(t *testing.T) {
	p := newPanel(t)
	service := admin.New(admin.Deps{DB: p.db})

	errs := make(chan error, 4)
	for range cap(errs) {
		go func() {
			_, err := service.GiveVeteranPack(context.Background(), admin.Action{AdminID: p.adminID, PlayerID: p.player}, "", false)
			errs <- err
		}()
	}
	var given int
	for range cap(errs) {
		err := <-errs
		var refused admin.Refused
		switch {
		case err == nil:
			given++
		case !errors.As(err, &refused):
			t.Errorf("a losing give failed with %v", err)
		}
	}
	if given != 1 {
		t.Errorf("%d packs given, want 1", given)
	}
}

// TestCards: a card is given with exact values, edited, and removed.
func TestCards(t *testing.T) {
	p := newPanel(t)
	p.must(t, "cards", map[string]any{"type": "ruby", "level": 10, "rarity": 5, "iv": 99.5, "ev": 12.34, "buffs": 2})

	owned := p.cards(t)
	if len(owned) != 1 {
		t.Fatalf("%d cards, want 1", len(owned))
	}
	card := owned[0]
	if card.Level != 10 || card.Rarity != 5 || card.IndividualValue != 99.5 || card.EffortValue != 1234 || card.Buffs != 2 || !card.Available {
		t.Errorf("card = %+v", card)
	}
	if got := p.load(t); got.SelectedCardID == nil || *got.SelectedCardID != card.ID {
		t.Error("a first card is not the selected one")
	}

	path := "cards/" + card.ID.String()
	p.must(t, path, map[string]any{"xp": 40, "reason": "lost to a bug"})
	p.must(t, path, map[string]any{"rarity": 1, "level": 10})
	if got := p.cards(t)[0]; got.Rarity != 1 || got.ExperiencePoints != 40 || got.EffortValue != 1234 || got.IndividualValue != 99.5 {
		t.Errorf("an edit of the rarity left %+v", got)
	}
	p.must(t, path, map[string]any{"level": 500})
	if got := p.cards(t)[0]; got.Level != 500 || got.ExperiencePoints != 0 || got.ExperiencePointsThreshold != got.GetNextLevelXP() {
		t.Errorf("a new level left %+v", got)
	}

	for wantMsg, body := range map[string]map[string]any{
		"Nothing changed":   {"level": 500, "rarity": 1},
		"between 0 and 0":   {"xp": 1},
		"between 0 and 150": {"level": 1, "xp": 151}, // 50*1*1 + 100
		"level must be":     {"level": 501},
		"Unknown rarity":    {"rarity": 6},
		"IV must be":        {"iv": 100.1},
		"EV must be":        {"ev": 15.01},
		"buffs must be":     {"buffs": 4},
	} {
		p.refused(t, path, wantMsg, body)
	}
	if got := p.cards(t)[0]; got.Level != 500 || got.Rarity != 1 {
		t.Errorf("a refused edit changed the card: %+v", got)
	}

	var listed []struct {
		ID   string
		Name string
		EV   float64
	}
	p.read(t, "/players/"+p.player+"/cards", &listed)
	if len(listed) != 1 || listed[0].ID != card.ID.String() || listed[0].Name != "Ruby Rose" || listed[0].EV != 12.34 {
		t.Errorf("listed = %+v", listed)
	}

	// Somebody else's card is out of reach.
	if code, _ := p.give(t, p.adminID, p.adminID, path, map[string]any{"level": 5}); code != http.StatusBadRequest {
		t.Errorf("a card edited through the wrong player = %d, want 400", code)
	}
	p.must(t, path+"/remove", map[string]any{})
	if n := len(p.cards(t)); n != 0 {
		t.Errorf("%d cards after the removal, want 0", n)
	}
	p.refused(t, path+"/remove", "no longer has", map[string]any{})
	if n := len(p.events(t, ledger.KindCardReleased)); n != 1 {
		t.Errorf("%d card.released rows, want 1", n)
	}
}

// TestBusyCards: a card somebody else counts on, or a session will write
// back, is neither edited nor removed.
func TestBusyCards(t *testing.T) {
	p := newPanel(t)
	p.must(t, "cards", map[string]any{"type": "ruby", "level": 1, "rarity": 0, "iv": 50, "ev": 0, "buffs": 0})
	card := p.cards(t)[0]
	path := "cards/" + card.ID.String()
	ctx := t.Context()

	busy := func(wantMsg string) {
		t.Helper()
		p.refused(t, path, wantMsg, map[string]any{"level": 5})
		p.refused(t, path+"/remove", wantMsg, map[string]any{})
	}

	if err := p.db.UpdateCard(ctx, card.ID, ant.Set(&models.Cards.Available, false)); err != nil {
		t.Fatal(err)
	}
	busy("listed")
	if err := p.db.UpdateCard(ctx, card.ID, ant.Set(&models.Cards.Available, true)); err != nil {
		t.Fatal(err)
	}

	trade := &models.Trade{
		InitiatorID: p.player, ReceiverID: p.adminID, OfferCards: []string{card.ID.String()}, ReceiveCards: []string{},
		Status: models.TradePending, ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := p.db.Trades.Insert(ctx, trade); err != nil {
		t.Fatal(err)
	}
	busy("open trade")
	if _, err := p.db.Trades.Where(ant.Eq(&models.Trades.ID, trade.ID)).Delete(ctx); err != nil {
		t.Fatal(err)
	}

	session := &models.CardUpgradeSession{PlayerID: p.player, CardID: card.ID, Status: models.UpgradeOpen, ExpiresAt: time.Now().Add(time.Hour)}
	if err := p.db.CardUpgradeSessions.Insert(ctx, session); err != nil {
		t.Fatal(err)
	}
	busy("forge session")
	if _, err := p.db.CardUpgradeSessions.Where(ant.Eq(&models.CardUpgradeSessions.ID, session.ID)).Delete(ctx); err != nil {
		t.Fatal(err)
	}

	p.must(t, path, map[string]any{"level": 5})
}

// TestCardStats: the preview is the game's own formula, EV included.
func TestCardStats(t *testing.T) {
	p := newPanel(t)
	card := &models.Card{CardType: "ruby", Level: 50, Rarity: 3, IndividualValue: 80, EffortValue: 1000, Buffs: 1}
	want := card.ComputedStats()

	var got struct{ Health, Aura, Armor, Damage, Healing, Speed int }
	p.read(t, "/card-stats?type=ruby&level=50&rarity=3&iv=80&ev=10&buffs=1", &got)
	if got.Health != want.Health || got.Damage != want.Damage || got.Armor != want.Armor || got.Aura != want.Aura {
		t.Errorf("stats = %+v, want %+v", got, want)
	}
}

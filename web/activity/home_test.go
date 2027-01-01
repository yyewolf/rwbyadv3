package activity

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/models"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// homePlayer is a dev-mode server with a fresh player logged in: a new id
// per test keeps reruns on the same database apart.
func homePlayer(t *testing.T) (*httptest.Server, *models.DB, string, string) {
	t.Helper()

	loadCards(t)
	id := snowflake.New(time.Now()).String()
	srv, db := newActivityServer(t, env.Dev, fakeOAuth{userID: id})
	makePlayer(t, db, id, "homefan")
	session, err := websession.CreateSession(t.Context(), db, id)
	if err != nil {
		t.Fatal(err)
	}
	return srv, db, id, session
}

// loadCards loads the card library once: stats, Grimm and the shop's card
// list read it.
func loadCards(t *testing.T) {
	t.Helper()
	cardsOnce.Do(func() {
		cs, err := cards.LoadCards("../../cards/yml")
		if err != nil {
			t.Fatal(err)
		}
		cards.Cards = cs
	})
}

var cardsOnce sync.Once

// giveCard adds an available card of cardType to the player's backpack.
func giveCard(t *testing.T, db *models.DB, playerID, cardType string) *models.Card {
	t.Helper()
	ctx := t.Context()

	// The card type row is shared with other packages' tests on the same
	// database (the market search reads Ruby's name and categories), so an
	// existing row is left as it is.
	if _, err := db.CardTypes.Find(ctx, cardType); models.IsNotFound(err) {
		if _, err := db.CardTypes.Upsert(ctx, &models.CardType{ID: cardType, Name: cardType}, ant.OnConflict(&models.CardTypes.ID)); err != nil {
			t.Fatal(err)
		}
	} else if err != nil {
		t.Fatal(err)
	}
	card := &models.Card{
		PlayerID:        playerID,
		CardType:        cardType,
		Available:       true,
		Level:           5,
		IndividualValue: 60,
		Metadata:        models.CardMetadata{Location: "inventory"},
		OwnedAt:         time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	return card
}

// call sends a request as callAs does and decodes its 200 answer.
func call[T any](t *testing.T, srv *httptest.Server, method, path, session, body string) T {
	t.Helper()
	resp, b := callAs(t, srv, method, path, session, body)
	return decode[T](t, resp, b)
}

func decode[T any](t *testing.T, resp *http.Response, body []byte) T {
	t.Helper()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var out T
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("bad body %s: %v", body, err)
	}
	return out
}

// errorMessage decodes the API error envelope's message.
func errorMessage(t *testing.T, body []byte) string {
	t.Helper()
	var e struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &e); err != nil || e.Error == nil {
		t.Fatalf("not an error body: %s", body)
	}
	return e.Error.Message
}

// TestCardsListSelectFavorite: the backpack lists the available cards with
// their /info numbers, selecting one moves the selection, and favourites
// toggle without erroring on a repeat.
func TestCardsListSelectFavorite(t *testing.T) {
	srv, db, id, session := homePlayer(t)
	giveSelectedCard(t, db, id)
	grimm := giveCard(t, db, id, "beowolf")
	// The list orders by position, and cards made here all start at 0.
	if _, err := db.Cards.Where(ant.Eq(&models.Cards.ID, grimm.ID)).
		Update(t.Context(), ant.Set(&models.Cards.Position, 1)); err != nil {
		t.Fatal(err)
	}

	col := call[activityCollection](t, srv, http.MethodGet, "/apis/activity/cards", session, "")
	if len(col.Cards) != 2 {
		t.Fatalf("%d cards, want 2", len(col.Cards))
	}
	if col.Cards[0].Number != 1 || col.Cards[1].Number != 2 {
		t.Errorf("numbers %d,%d, want 1,2", col.Cards[0].Number, col.Cards[1].Number)
	}
	if col.SelectedID != col.Cards[0].ID {
		t.Errorf("selected %q, want the ruby card %q", col.SelectedID, col.Cards[0].ID)
	}
	if !col.Cards[1].Grimm || col.Cards[0].Grimm {
		t.Errorf("grimm flags %v,%v, want false,true", col.Cards[0].Grimm, col.Cards[1].Grimm)
	}
	if col.Cards[0].Stats.Health == 0 {
		t.Error("ruby has no computed health")
	}

	col = call[activityCollection](t, srv, http.MethodPut, "/apis/activity/cards/selected", session,
		fmt.Sprintf(`{"card":%q}`, grimm.ID))
	if col.SelectedID != grimm.ID.String() {
		t.Errorf("selected %q after select, want %q", col.SelectedID, grimm.ID)
	}

	for range 2 {
		call[struct{}](t, srv, http.MethodPut, "/apis/activity/cards/favorite", session,
			fmt.Sprintf(`{"card":%q,"favorite":true}`, grimm.ID))
	}
	col = call[activityCollection](t, srv, http.MethodGet, "/apis/activity/cards", session, "")
	if !col.Cards[1].Favorite {
		t.Error("the beowolf is not a favourite")
	}
	call[struct{}](t, srv, http.MethodPut, "/apis/activity/cards/favorite", session,
		fmt.Sprintf(`{"card":%q,"favorite":false}`, grimm.ID))
	col = call[activityCollection](t, srv, http.MethodGet, "/apis/activity/cards", session, "")
	if col.Cards[1].Favorite {
		t.Error("the beowolf is still a favourite")
	}
}

// TestCardsSelectSomeoneElses: another player's card cannot be selected.
func TestCardsSelectSomeoneElses(t *testing.T) {
	srv, db, _, session := homePlayer(t)
	other := snowflake.New(time.Now()).String()
	makePlayer(t, db, other, "someoneelse")
	card := giveCard(t, db, other, "ruby")

	resp, body := callAs(t, srv, http.MethodPut, "/apis/activity/cards/selected", session, fmt.Sprintf(`{"card":%q}`, card.ID))
	if resp.StatusCode != http.StatusNotFound || errorCode(t, body) != "card_gone" {
		t.Fatalf("got %d %s, want 404 card_gone", resp.StatusCode, body)
	}
}

// TestShopBuyAndRefuse: a purchase moves the wallet, and the rules' refusals
// come back as sentences.
func TestShopBuyAndRefuse(t *testing.T) {
	srv, _, _, session := homePlayer(t)

	s := call[activityShop](t, srv, http.MethodGet, "/apis/activity/shop", session, "")
	if s.Liens != 500 || s.BoostUntil != nil || len(s.Items) == 0 || len(s.Cards) == 0 {
		t.Fatalf("fresh shop = %+v", s)
	}

	out := call[struct {
		Message string       `json:"message"`
		Shop    activityShop `json:"shop"`
	}](t, srv, http.MethodPost, "/apis/activity/shop/buy", session, `{"item":"xp_boost"}`)
	if out.Shop.Liens != 500-325 || out.Shop.BoostUntil == nil {
		t.Errorf("after an hour of boost: liens %d, boost %v", out.Shop.Liens, out.Shop.BoostUntil)
	}
	if out.Message != "XP boost extended by 1 hour." {
		t.Errorf("message %q", out.Message)
	}

	resp, body := callAs(t, srv, http.MethodPost, "/apis/activity/shop/buy", session, `{"item":"boxes"}`)
	if resp.StatusCode != http.StatusConflict || errorMessage(t, body) != "You don't have enough liens..." {
		t.Errorf("buying boxes broke: got %d %s", resp.StatusCode, body)
	}
	resp, body = callAs(t, srv, http.MethodPost, "/apis/activity/shop/buy", session, `{"item":"xp_boost","amount":101}`)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("101 hours: got %d %s, want 409", resp.StatusCode, body)
	}
	resp, body = callAs(t, srv, http.MethodPost, "/apis/activity/shop/buy", session, `{"item":"boxes","card":"ruby"}`)
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("a card on classic boxes: got %d %s, want 409", resp.StatusCode, body)
	}
}

// TestMissionsRefusals: the kinds are listed, and the wrong kind of card or
// the selected one is refused before anything is scheduled.
func TestMissionsRefusals(t *testing.T) {
	srv, db, id, session := homePlayer(t)
	giveSelectedCard(t, db, id)
	ruby := giveCard(t, db, id, "ruby")
	grimm := giveCard(t, db, id, "beowolf")

	m := call[activityMissions](t, srv, http.MethodGet, "/apis/activity/missions", session, "")
	if len(m.Expeditions) != 0 || len(m.Kinds) != 2 || m.Kinds[0].Kind != "mission" || m.Kinds[1].Takes != "grimm" {
		t.Fatalf("missions = %+v", m)
	}

	resp, body := callAs(t, srv, http.MethodPost, "/apis/activity/missions", session, fmt.Sprintf(`{"kind":"hunt","card":%q}`, ruby.ID))
	if resp.StatusCode != http.StatusConflict || errorMessage(t, body) != "Hunts are for Grimm, send a character on /mission." {
		t.Errorf("ruby on a hunt: got %d %s", resp.StatusCode, body)
	}
	resp, body = callAs(t, srv, http.MethodPost, "/apis/activity/missions", session, fmt.Sprintf(`{"kind":"mission","card":%q}`, grimm.ID))
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("a grimm on a mission: got %d %s", resp.StatusCode, body)
	}

	col := call[activityCollection](t, srv, http.MethodGet, "/apis/activity/cards", session, "")
	resp, body = callAs(t, srv, http.MethodPost, "/apis/activity/missions", session, fmt.Sprintf(`{"kind":"mission","card":%q}`, col.SelectedID))
	if resp.StatusCode != http.StatusConflict || errorMessage(t, body) != "Your selected card cannot leave, select another one first." {
		t.Errorf("the selected card: got %d %s", resp.StatusCode, body)
	}
}

// TestDungeonEnter: a run starts once, spending one use; entering again
// resumes it; without uses or a card it is refused.
func TestDungeonEnter(t *testing.T) {
	srv, db, id, session := homePlayer(t)
	if err := db.PlayerLimits.Insert(t.Context(), &models.PlayerLimit{PlayerID: id, DungeonsLeft: 1}); err != nil {
		t.Fatal(err)
	}

	resp, body := callAs(t, srv, http.MethodPost, "/apis/activity/dungeon?instance=dev", session, `{}`)
	if resp.StatusCode != http.StatusConflict || errorMessage(t, body) != "Pick a card first: a run fights with your selected card." {
		t.Fatalf("no card: got %d %s", resp.StatusCode, body)
	}

	giveSelectedCard(t, db, id)
	first := call[struct {
		ID      string `json:"id"`
		Resumed bool   `json:"resumed"`
	}](t, srv, http.MethodPost, "/apis/activity/dungeon?instance=dev", session, `{"channel":"123"}`)
	if first.ID == "" || first.Resumed {
		t.Fatalf("first enter = %+v", first)
	}
	again := call[struct {
		ID      string `json:"id"`
		Resumed bool   `json:"resumed"`
	}](t, srv, http.MethodPost, "/apis/activity/dungeon?instance=dev", session, `{}`)
	if again.ID != first.ID || !again.Resumed {
		t.Fatalf("second enter = %+v, want a resume of %s", again, first.ID)
	}

	// Finish the run: with no uses left, a new one is refused.
	if _, err := db.Dungeons.Where(ant.Eq(&models.Dungeons.PlayerID, id)).
		Update(t.Context(), ant.Set(&models.Dungeons.Status, models.DungeonWon)); err != nil {
		t.Fatal(err)
	}
	resp, body = callAs(t, srv, http.MethodPost, "/apis/activity/dungeon?instance=dev", session, `{}`)
	if resp.StatusCode != http.StatusConflict || errorMessage(t, body) != "You have no dungeon runs left for now." {
		t.Fatalf("no uses: got %d %s", resp.StatusCode, body)
	}
}

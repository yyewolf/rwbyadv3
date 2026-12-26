package lootbox

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// useTestCards points the global card library Open rolls from at the
// hand-built test library, and restores it when the test ends.
func useTestCards(t *testing.T) map[string]*cards.Card {
	t.Helper()

	cs := grantTestCards()
	old := cards.Cards
	cards.Cards = cs
	t.Cleanup(func() { cards.Cards = old })

	return cs
}

// openTestEnv opens a fresh database, points the global card library at
// the hand-built test library, and seeds its card type rows so the
// rolled inventory cards satisfy the cards.card_type foreign key.
func openTestEnv(t *testing.T) (*models.DB, map[string]*cards.Card) {
	t.Helper()

	db := testDB(t)
	cs := useTestCards(t)
	seedCardTypes(t, db, cs)

	return db, cs
}

// seedCardTypes writes the library's card type rows so inventory cards
// satisfy the cards.card_type foreign key.
func seedCardTypes(t *testing.T, db *models.DB, cs map[string]*cards.Card) {
	t.Helper()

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
}

// openTestPlayer inserts a player and removes it, its boxes, its cards
// and its badges when the test ends.
func openTestPlayer(t *testing.T, db *models.DB, id string) *models.Player {
	t.Helper()

	p := models.NewPlayer(id, "open-db-test")
	if err := db.Players.Insert(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, id)).Delete(ctx)
		_, _ = db.PlayerBadges.Where(ant.Eq(&models.PlayerBadges.PlayerID, id)).Delete(ctx)
		_, _ = db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, id)).Delete(ctx)
		_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, id)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(ctx)
	})

	return p
}

// giveCard inserts one card of the given type for the player.
func giveCard(t *testing.T, db *models.DB, playerID, cardType string) {
	t.Helper()

	card := &models.Card{
		PlayerID:  playerID,
		CardType:  cardType,
		Available: true,
		Level:     1,
		Metadata:  models.CardMetadata{Location: "inventory"},
		OwnedAt:   openNow,
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(t.Context(), card); err != nil {
		t.Fatal(err)
	}
}

// openTestBox grants one box row.
func openTestBox(t *testing.T, db *models.DB, playerID string, box *models.LootBox) {
	t.Helper()

	box.PlayerID = playerID
	if err := db.LootBoxes.Insert(t.Context(), box); err != nil {
		t.Fatal(err)
	}
}

func openReq(playerID string, kind Kind, count, backpackSize int) OpenRequest {
	return OpenRequest{
		Rand:         lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)),
		PlayerID:     playerID,
		Kind:         kind,
		Count:        count,
		BackpackSize: backpackSize,
		Now:          openNow,
	}
}

// TestOpenOne: opening the oldest box of a kind rolls one card — the
// rare tier never rolls below Uncommon — and the box row is gone.
func TestOpenOne(t *testing.T) {
	db, _ := openTestEnv(t)
	p := openTestPlayer(t, db, "open-one")
	openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxRare})

	res, err := Open(t.Context(), db, openReq(p.ID, Kind(models.LootBoxRare), 1, 20))
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Cards) != 1 {
		t.Fatalf("%d cards, want 1", len(res.Cards))
	}
	card := res.Cards[0]
	if card.Rarity < 1 {
		t.Fatalf("rarity %d, want at least Uncommon from the rare floor", card.Rarity)
	}
	if card.PlayerID != p.ID {
		t.Fatalf("card belongs to %q, want %q", card.PlayerID, p.ID)
	}

	left, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, p.ID)).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d boxes left, want the row gone", left)
	}
}

// TestOpenKindSet: a set box rolls a card whose family carries the set.
func TestOpenKindSet(t *testing.T) {
	db, cs := openTestEnv(t)
	p := openTestPlayer(t, db, "open-set")
	openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxSpecial, SetID: &teamRWBY})

	res, err := Open(t.Context(), db, openReq(p.ID, Kind("set:Team RWBY"), 1, 20))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Cards) != 1 {
		t.Fatalf("%d cards, want 1", len(res.Cards))
	}

	family := cs[res.Cards[0].CardType]
	if family == nil || !slices.Contains(family.Base().Categories, "Team RWBY") {
		t.Fatalf("rolled %q, want a card from the Team RWBY set", res.Cards[0].CardType)
	}
}

// TestOpenBulkSkipsSpecial: a bulk open takes every classic and rare box,
// never the special one, and numbers the cards consecutively.
func TestOpenBulkSkipsSpecial(t *testing.T) {
	db, _ := openTestEnv(t)
	p := openTestPlayer(t, db, "open-bulk")
	for range 3 {
		openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxClassic})
	}
	for range 2 {
		openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxRare})
	}
	openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxSpecial})

	res, err := Open(t.Context(), db, openReq(p.ID, KindBulk, -1, 20))
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Cards) != 5 {
		t.Fatalf("%d cards, want 5: the classic and rare boxes", len(res.Cards))
	}
	if res.Left != 0 {
		t.Fatalf("Left = %d, want 0", res.Left)
	}
	for i, card := range res.Cards {
		if want := float64(i); card.Position != want {
			t.Fatalf("card %d position = %v, want %v", i, card.Position, want)
		}
	}

	boxes, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, p.ID)).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(boxes) != 1 || boxes[0].Type != models.LootBoxSpecial {
		t.Fatalf("left %d box(es), want only the special one", len(boxes))
	}
}

// TestOpenBulkStopsAtSlots: nineteen boxes and five free slots open
// exactly five, and Left reports the fourteen still on the shelf.
func TestOpenBulkStopsAtSlots(t *testing.T) {
	db, _ := openTestEnv(t)
	p := openTestPlayer(t, db, "open-slots")
	if _, err := db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Update(t.Context(),
		ant.Set(&models.Players.BackpackReservedSlots, int64(15)),
	); err != nil {
		t.Fatal(err)
	}
	for range 19 {
		openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxClassic})
	}

	res, err := Open(t.Context(), db, openReq(p.ID, KindBulk, -1, 20))
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Cards) != 5 {
		t.Fatalf("%d cards, want 5", len(res.Cards))
	}
	if res.Left != 14 {
		t.Fatalf("Left = %d, want 14", res.Left)
	}

	left, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, p.ID)).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if left != 14 {
		t.Fatalf("%d boxes left, want 14", left)
	}
}

// TestOpenNoSlots: a full backpack refuses the open and keeps the box.
func TestOpenNoSlots(t *testing.T) {
	db, _ := openTestEnv(t)
	p := openTestPlayer(t, db, "open-noslots")
	if _, err := db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Update(t.Context(),
		ant.Set(&models.Players.BackpackReservedSlots, int64(20)),
	); err != nil {
		t.Fatal(err)
	}
	openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxClassic})

	if _, err := Open(t.Context(), db, openReq(p.ID, Kind(models.LootBoxClassic), 1, 20)); !errors.Is(err, ErrNoSlots) {
		t.Fatalf("err = %v, want ErrNoSlots", err)
	}

	left, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, p.ID)).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if left != 1 {
		t.Fatalf("%d boxes left after the refusal, want 1", left)
	}
}

// TestOpenNoBox: opening a kind the shelf does not hold is refused.
func TestOpenNoBox(t *testing.T) {
	db, _ := openTestEnv(t)
	p := openTestPlayer(t, db, "open-nobox")

	if _, err := Open(t.Context(), db, openReq(p.ID, Kind(models.LootBoxClassic), 1, 20)); !errors.Is(err, ErrNoBox) {
		t.Fatalf("err = %v, want ErrNoBox", err)
	}
}

// TestOpenConcurrent: two opens of the last box at once serialize on the
// player's row — exactly one succeeds, the other finds the box gone, and
// one card exists in total.
func TestOpenConcurrent(t *testing.T) {
	db, _ := openTestEnv(t)
	p := openTestPlayer(t, db, "open-concurrent")
	openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxClassic})

	req := openReq(p.ID, Kind(models.LootBoxClassic), 1, 20)

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = Open(t.Context(), db, req)
		}()
	}
	wg.Wait()

	opened, refused := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			opened++
		case errors.Is(err, ErrNoBox):
			refused++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if opened != 1 || refused != 1 {
		t.Fatalf("%d opens succeeded, %d refused; want one of each", opened, refused)
	}

	n, err := db.PlayerCards(p.ID).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d cards after two concurrent opens, want 1", n)
	}
}

// TestOpenSelectsFirstCard: a player with no selected card has the opened
// card selected after the open.
func TestOpenSelectsFirstCard(t *testing.T) {
	db, _ := openTestEnv(t)
	p := openTestPlayer(t, db, "open-select")
	openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxClassic})

	res, err := Open(t.Context(), db, openReq(p.ID, Kind(models.LootBoxClassic), 1, 20))
	if err != nil {
		t.Fatal(err)
	}

	player, err := db.Players.
		Where(ant.Eq(&models.Players.ID, p.ID)).
		IncludeOne(&models.Players.SelectedCard).
		Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if player.SelectedCard == nil {
		t.Fatal("no selected card after the first open")
	}
	if player.SelectedCard.ID != res.Cards[0].ID {
		t.Fatalf("selected card %s, want the opened card %s", player.SelectedCard.ID, res.Cards[0].ID)
	}
}

// TestOpenBoxRecords: opening one classic box records one box.opened and
// one card.created per card it made, with the card's type, rarity, IV and
// the box it came from in the data.
func TestOpenBoxRecords(t *testing.T) {
	db, _ := openTestEnv(t)
	p := openTestPlayer(t, db, "open-records")
	openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxClassic})

	res, err := Open(t.Context(), db, openReq(p.ID, Kind(models.LootBoxClassic), 1, 20))
	if err != nil {
		t.Fatal(err)
	}

	evs, err := db.Events.Where(ant.Eq(&models.Events.PlayerID, p.ID)).All(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, p.ID)).Delete(context.Background())
	})

	var opened, created []*models.Event
	for _, e := range evs {
		switch e.Kind {
		case string(ledger.KindBoxOpened):
			opened = append(opened, e)
		case string(ledger.KindCardCreated):
			created = append(created, e)
		}
	}
	if len(opened) != 1 {
		t.Fatalf("%d box.opened events, want 1", len(opened))
	}
	if len(created) != len(res.Cards) {
		t.Fatalf("%d card.created events, want %d", len(created), len(res.Cards))
	}

	card := res.Cards[0]
	e := created[0]
	if e.CardID == nil || *e.CardID != card.ID {
		t.Errorf("card.created CardID = %v, want %s", e.CardID, card.ID)
	}
	if e.Data["type"] != card.CardType || e.Data["type"] == "" {
		t.Errorf("card.created data.type = %v, want %q", e.Data["type"], card.CardType)
	}
	if e.Data["box_type"] != string(models.LootBoxClassic) {
		t.Errorf("card.created data.box_type = %v, want %q", e.Data["box_type"], models.LootBoxClassic)
	}

	o := opened[0]
	if o.Data["box"] != string(models.LootBoxClassic) {
		t.Errorf("box.opened data.box = %v, want %q", o.Data["box"], models.LootBoxClassic)
	}
	contents, ok := o.Data["contents"].([]any)
	if !ok || len(contents) != 1 {
		t.Fatalf("box.opened data.contents = %v, want the one card type", o.Data["contents"])
	}
	if contents[0] != card.CardType {
		t.Errorf("box.opened contents[0] = %v, want %q", contents[0], card.CardType)
	}
}

// teamRWBY is the set the test library carries on two families.
var teamRWBY = "Team RWBY"

// openNow pins the pick's clock: nothing is in season and no test card
// carries a release date, so tier boxes roll base cards.
var openNow = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

// badgeTestCards is the open test library with all four RWBY members, so
// the set needs four families to complete.
func badgeTestCards() map[string]*cards.Card {
	cs := grantTestCards()
	cs["blake-belladonna"] = &cards.Card{ID: "blake-belladonna", Name: "Blake Belladonna", Categories: []string{teamRWBY}}
	cs["yang-xiao-long"] = &cards.Card{ID: "yang-xiao-long", Name: "Yang Xiao Long", Categories: []string{teamRWBY}}
	return cs
}

// TestOpenReportsNewBadge: the card that completes a team earns its
// badge, and the open reports it.
func TestOpenReportsNewBadge(t *testing.T) {
	db := testDB(t)
	cs := badgeTestCards()
	old := cards.Cards
	cards.Cards = cs
	t.Cleanup(func() { cards.Cards = old })
	seedCardTypes(t, db, cs)

	p := openTestPlayer(t, db, "open-badge")
	// Ruby, Weiss and Yang leave Blake as the missing member.
	for _, cardType := range []string{"ruby", "weiss-schnee", "yang-xiao-long"} {
		giveCard(t, db, p.ID, cardType)
	}
	cardID := "blake-belladonna"
	openTestBox(t, db, p.ID, &models.LootBox{Type: models.LootBoxSpecial, CardTypeID: &cardID})

	res, err := Open(t.Context(), db, openReq(p.ID, KindCard, 1, 20))
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Cards) != 1 || res.Cards[0].CardType != "blake-belladonna" {
		t.Fatalf("opened %v, want the Blake card", res.Cards)
	}
	if !slices.ContainsFunc(res.NewBadges, func(b badges.Badge) bool { return b.ID == "team-rwby" }) {
		t.Fatalf("NewBadges = %v, want team-rwby", res.NewBadges)
	}
}

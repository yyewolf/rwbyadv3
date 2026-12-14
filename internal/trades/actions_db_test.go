package trades

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// insertOffer writes an open offer straight to the table, so tests can build
// situations Create would refuse (crossing offers, shared cards).
func insertOffer(t *testing.T, s *Service, from, to string, give, get []uuid.UUID, giveLiens, getLiens int64) *models.Trade {
	t.Helper()
	tr := &models.Trade{
		InitiatorID:  from,
		ReceiverID:   to,
		OfferCards:   idStrings(give),
		ReceiveCards: idStrings(get),
		OfferLiens:   giveLiens,
		ReceiveLiens: getLiens,
		Status:       models.TradePending,
		ExpiresAt:    testNow.Add(OfferLifetime),
	}
	if err := s.DB.Trades.Insert(t.Context(), tr); err != nil {
		t.Fatal(err)
	}
	return tr
}

func reload(t *testing.T, s *Service, id uuid.UUID) *models.Trade {
	t.Helper()
	tr, err := s.DB.Trades.Find(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func owner(t *testing.T, s *Service, card uuid.UUID) string {
	t.Helper()
	c, err := s.DB.Cards.Find(t.Context(), card)
	if err != nil {
		t.Fatal(err)
	}
	return c.PlayerID
}

func liens(t *testing.T, s *Service, id string) int64 {
	t.Helper()
	p, err := s.DB.Players.Find(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p.Liens
}

func TestAcceptHappy(t *testing.T) {
	s, n := newService(t)
	a := newPlayer(t, s.DB, 500)
	b := newPlayer(t, s.DB, 100)
	mine := newCard(t, s.DB, a.ID, true)
	theirs := newCard(t, s.DB, b.ID, true)
	tr := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{mine}, []uuid.UUID{theirs}, 200, 50)

	got, _, err := s.Accept(t.Context(), tr.ID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.TradeAccepted || got.ClosedAt == nil {
		t.Errorf("returned %q closed=%v", got.Status, got.ClosedAt)
	}
	if st := reload(t, s, tr.ID).Status; st != models.TradeAccepted {
		t.Errorf("status = %q", st)
	}
	if owner(t, s, mine) != b.ID || owner(t, s, theirs) != a.ID {
		t.Error("cards did not swap")
	}
	if la, lb := liens(t, s, a.ID), liens(t, s, b.ID); la != 350 || lb != 250 || la+lb != 600 {
		t.Errorf("liens a=%d b=%d, want 350/250", la, lb)
	}
	if n.closed != 1 {
		t.Errorf("closed notified %d times", n.closed)
	}
}

func TestAcceptReceiverSlotsKeepsPending(t *testing.T) {
	s, n := newService(t)
	a := newPlayer(t, s.DB, 0)
	b := newPlayer(t, s.DB, 0)
	mine := newCard(t, s.DB, a.ID, true)
	for range 10 {
		newCard(t, s.DB, b.ID, true)
	}
	tr := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{mine}, nil, 0, 0)

	if _, _, err := s.Accept(t.Context(), tr.ID, b.ID); !errors.Is(err, ErrYourSlots) {
		t.Fatalf("err = %v, want ErrYourSlots", err)
	}
	if st := reload(t, s, tr.ID).Status; st != models.TradePending {
		t.Errorf("status = %q, want pending", st)
	}
	if owner(t, s, mine) != a.ID {
		t.Error("card moved")
	}
	if n.closed != 0 {
		t.Error("closed notified for a pending offer")
	}
}

func TestAcceptOverLimitButNetZero(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 0)
	b := newPlayer(t, s.DB, 0)
	mine := newCard(t, s.DB, a.ID, true)
	theirs := newCard(t, s.DB, b.ID, true)
	for range 11 { // 12 cards in a 10 slot pack
		newCard(t, s.DB, b.ID, true)
	}
	tr := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{mine}, []uuid.UUID{theirs}, 0, 0)

	if _, _, err := s.Accept(t.Context(), tr.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if owner(t, s, mine) != b.ID {
		t.Error("card did not move")
	}
}

func TestAcceptSenderCardListed(t *testing.T) {
	s, n := newService(t)
	a := newPlayer(t, s.DB, 0)
	b := newPlayer(t, s.DB, 0)
	mine := newCard(t, s.DB, a.ID, false)
	theirs := newCard(t, s.DB, b.ID, true)
	tr := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{mine}, []uuid.UUID{theirs}, 0, 0)

	if _, _, err := s.Accept(t.Context(), tr.ID, b.ID); !errors.Is(err, ErrCardBusy) {
		t.Fatalf("err = %v, want ErrCardBusy", err)
	}
	got := reload(t, s, tr.ID)
	if got.Status != models.TradeFailed || got.FailReason == nil || *got.FailReason == "" {
		t.Errorf("status=%q reason=%v", got.Status, got.FailReason)
	}
	if owner(t, s, mine) != a.ID || owner(t, s, theirs) != b.ID {
		t.Error("a card moved")
	}
	if n.closed != 1 {
		t.Errorf("closed notified %d times", n.closed)
	}
}

func TestAcceptSenderLiensGone(t *testing.T) {
	s, n := newService(t)
	a := newPlayer(t, s.DB, 10)
	b := newPlayer(t, s.DB, 0)
	theirs := newCard(t, s.DB, b.ID, true)
	tr := insertOffer(t, s, a.ID, b.ID, nil, []uuid.UUID{theirs}, 100, 0)

	if _, _, err := s.Accept(t.Context(), tr.ID, b.ID); !errors.Is(err, ErrTheirLiens) {
		t.Fatalf("err = %v, want ErrTheirLiens", err)
	}
	if got := reload(t, s, tr.ID); got.Status != models.TradeFailed || got.FailReason == nil {
		t.Errorf("status=%q reason=%v", got.Status, got.FailReason)
	}
	if owner(t, s, theirs) != b.ID || liens(t, s, a.ID) != 10 || liens(t, s, b.ID) != 0 {
		t.Error("something moved")
	}
	if n.closed != 1 {
		t.Errorf("closed notified %d times", n.closed)
	}
}

func TestAcceptReceiverLiensKeepsPending(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 0)
	b := newPlayer(t, s.DB, 5)
	mine := newCard(t, s.DB, a.ID, true)
	tr := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{mine}, nil, 0, 50)

	if _, _, err := s.Accept(t.Context(), tr.ID, b.ID); !errors.Is(err, ErrNotEnoughLiens) {
		t.Fatalf("err = %v, want ErrNotEnoughLiens", err)
	}
	if st := reload(t, s, tr.ID).Status; st != models.TradePending {
		t.Errorf("status = %q", st)
	}
}

func TestAcceptExpired(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 100)
	b := newPlayer(t, s.DB, 0)
	tr := insertOffer(t, s, a.ID, b.ID, nil, nil, 10, 0)
	s.Now = func() time.Time { return testNow.Add(OfferLifetime + time.Second) }

	if _, _, err := s.Accept(t.Context(), tr.ID, b.ID); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("err = %v, want ErrNotOpen", err)
	}
	if liens(t, s, a.ID) != 100 {
		t.Error("liens moved")
	}
}

func TestAcceptWrongPlayer(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 100)
	b := newPlayer(t, s.DB, 0)
	tr := insertOffer(t, s, a.ID, b.ID, nil, nil, 10, 0)

	if _, _, err := s.Accept(t.Context(), tr.ID, a.ID); !errors.Is(err, ErrNotYours) {
		t.Fatalf("err = %v, want ErrNotYours", err)
	}
}

func TestAcceptConcurrentOnce(t *testing.T) {
	s, n := newService(t)
	a := newPlayer(t, s.DB, 100)
	b := newPlayer(t, s.DB, 0)
	mine := newCard(t, s.DB, a.ID, true)
	tr := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{mine}, nil, 40, 0)

	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, errs[i] = s.Accept(t.Context(), tr.ID, b.ID)
		}()
	}
	wg.Wait()

	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrNotOpen):
			t.Errorf("unexpected error %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d accepts succeeded, want 1", ok)
	}
	if owner(t, s, mine) != b.ID || liens(t, s, a.ID) != 60 || liens(t, s, b.ID) != 40 {
		t.Error("transfer did not happen exactly once")
	}
	if n.closed != 1 {
		t.Errorf("closed notified %d times", n.closed)
	}
}

func TestAcceptCrossingNoDeadlock(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 100000)
	b := newPlayer(t, s.DB, 100000)

	for range 20 {
		ca := newCard(t, s.DB, a.ID, true)
		cb := newCard(t, s.DB, b.ID, true)
		ab := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{ca}, nil, 1, 0)
		ba := insertOffer(t, s, b.ID, a.ID, []uuid.UUID{cb}, nil, 1, 0)

		done := make(chan error, 2)
		go func() { _, _, err := s.Accept(t.Context(), ab.ID, b.ID); done <- err }()
		go func() { _, _, err := s.Accept(t.Context(), ba.ID, a.ID); done <- err }()
		for range 2 {
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("accepts did not finish: deadlock")
			}
		}
		if owner(t, s, ca) != b.ID || owner(t, s, cb) != a.ID {
			t.Fatal("cards did not cross")
		}
		// Keep the packs below the limit for the next round.
		for _, c := range []uuid.UUID{ca, cb} {
			if _, err := s.DB.Cards.Where(ant.Eq(&models.Cards.ID, c)).Delete(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestAcceptSharedCard(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 0)
	b := newPlayer(t, s.DB, 0)
	c := newPlayer(t, s.DB, 0)
	card := newCard(t, s.DB, a.ID, true)
	one := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{card}, nil, 0, 0)
	two := insertOffer(t, s, a.ID, c.ID, []uuid.UUID{card}, nil, 0, 0)

	if _, _, err := s.Accept(t.Context(), one.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Accept(t.Context(), two.ID, c.ID); err == nil {
		t.Fatal("second accept of a traded card succeeded")
	}
	if st := reload(t, s, two.ID).Status; st != models.TradeFailed {
		t.Errorf("status = %q, want failed", st)
	}
	if owner(t, s, card) != b.ID {
		t.Error("card not with the first accepter")
	}
}

func TestAcceptClearsSelectedCard(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 0)
	b := newPlayer(t, s.DB, 0)
	mine := newCard(t, s.DB, a.ID, true)
	if err := s.DB.UpdatePlayer(t.Context(), a.ID, ant.Set(&models.Players.SelectedCardID, &mine)); err != nil {
		t.Fatal(err)
	}
	tr := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{mine}, nil, 0, 0)

	if _, _, err := s.Accept(t.Context(), tr.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	p, err := s.DB.Players.Find(t.Context(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.SelectedCardID != nil {
		t.Errorf("selected card still %v", *p.SelectedCardID)
	}
}

func TestDeclineCancelRoles(t *testing.T) {
	s, n := newService(t)
	a := newPlayer(t, s.DB, 100)
	b := newPlayer(t, s.DB, 0)
	c := newPlayer(t, s.DB, 0)

	one := insertOffer(t, s, a.ID, b.ID, nil, nil, 10, 0)
	if _, err := s.Decline(t.Context(), one.ID, a.ID); !errors.Is(err, ErrNotYours) {
		t.Errorf("sender declining: %v", err)
	}
	if _, err := s.Cancel(t.Context(), one.ID, b.ID); !errors.Is(err, ErrNotYours) {
		t.Errorf("receiver cancelling: %v", err)
	}
	if _, err := s.Decline(t.Context(), one.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if st := reload(t, s, one.ID).Status; st != models.TradeDeclined {
		t.Errorf("status = %q", st)
	}
	if _, err := s.Cancel(t.Context(), one.ID, a.ID); !errors.Is(err, ErrNotOpen) {
		t.Errorf("cancel after decline: %v", err)
	}

	two := insertOffer(t, s, a.ID, c.ID, nil, nil, 10, 0)
	got, err := s.Cancel(t.Context(), two.ID, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.TradeCancelled || reload(t, s, two.ID).Status != models.TradeCancelled {
		t.Errorf("status = %q", got.Status)
	}
	if n.closed != 2 {
		t.Errorf("closed notified %d times, want 2", n.closed)
	}
}

func TestCounter(t *testing.T) {
	s, n := newService(t)
	a := newPlayer(t, s.DB, 500)
	b := newPlayer(t, s.DB, 500)
	mine := newCard(t, s.DB, a.ID, true)
	theirs := newCard(t, s.DB, b.ID, true)
	old := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{mine}, nil, 0, 0)

	nt, err := s.Counter(t.Context(), old.ID, b.ID, Offer{
		Give:      []uuid.UUID{theirs},
		Get:       []uuid.UUID{mine},
		GiveLiens: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if st := reload(t, s, old.ID).Status; st != models.TradeCountered {
		t.Errorf("old status = %q", st)
	}
	got := reload(t, s, nt.ID)
	if got.Status != models.TradePending || got.InitiatorID != b.ID || got.ReceiverID != a.ID {
		t.Errorf("new offer %q %s->%s", got.Status, got.InitiatorID, got.ReceiverID)
	}
	if got.ParentID == nil || *got.ParentID != old.ID {
		t.Errorf("parent = %v", got.ParentID)
	}
	if got.OfferLiens != 20 || len(got.OfferCards) != 1 || len(got.ReceiveCards) != 1 {
		t.Errorf("contents %+v", got)
	}
	if n.offered != 1 || n.closed != 1 {
		t.Errorf("offered=%d closed=%d", n.offered, n.closed)
	}
}

func TestCounterRejectsBadOfferKeepsOld(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 0)
	b := newPlayer(t, s.DB, 5)
	old := insertOffer(t, s, a.ID, b.ID, nil, nil, 0, 0)

	if _, err := s.Counter(t.Context(), old.ID, b.ID, Offer{GiveLiens: 50}); !errors.Is(err, ErrNotEnoughLiens) {
		t.Fatalf("err = %v", err)
	}
	if st := reload(t, s, old.ID).Status; st != models.TradePending {
		t.Errorf("old status = %q", st)
	}
	if _, err := s.Counter(t.Context(), old.ID, a.ID, Offer{GiveLiens: 1}); !errors.Is(err, ErrNotYours) {
		t.Errorf("sender countering: %v", err)
	}
}

// badgeTestCards is the library the accept badge test runs against: four
// Team RWBY families and four Team JNPR ones.
func badgeTestCards() map[string]*cards.Card {
	team := func(name string, members ...string) map[string]*cards.Card {
		out := make(map[string]*cards.Card, len(members))
		for _, id := range members {
			out[id] = &cards.Card{ID: id, Name: id, Categories: []string{name}}
		}
		return out
	}

	cs := map[string]*cards.Card{}
	for _, part := range []map[string]*cards.Card{
		team("Team RWBY", "ruby", "weiss-schnee", "blake-belladonna", "yang-xiao-long"),
		team("Team JNPR", "jaune-arc", "nora-valkyrie", "pyrrha-nikos", "lie-ren"),
	} {
		for id, c := range part {
			cs[id] = c
		}
	}
	return cs
}

// newTypedCard gives the player a card of the given type, seeding the
// card type row the cards.card_type foreign key needs.
func newTypedCard(t *testing.T, db *models.DB, playerID, cardType string) uuid.UUID {
	t.Helper()
	ctx := t.Context()

	c := badgeTestCards()[cardType]
	if c == nil {
		t.Fatalf("no test card %q", cardType)
	}
	row := &models.CardType{ID: cardType, Name: c.Name, SCategories: strings.ToLower(strings.Join(c.Categories, ";"))}
	if _, err := db.CardTypes.Upsert(ctx, row, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	card := &models.Card{
		PlayerID:  playerID,
		CardType:  cardType,
		Available: true,
		Level:     1,
		OwnedAt:   time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	return card.ID
}

// holdsBadge reports whether the player holds the badge.
func holdsBadge(t *testing.T, db *models.DB, playerID, badgeID string) bool {
	t.Helper()

	held, err := badges.ForPlayer(t.Context(), db, playerID)
	if err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(held, func(e badges.Earned) bool { return e.ID == badgeID })
}

// TestAcceptAwardsBothSides: a trade can complete a team on either side.
// The receiver's new badges come back from Accept; the initiator's are
// awarded silently.
func TestAcceptAwardsBothSides(t *testing.T) {
	s, _ := newService(t)
	old := cards.Cards
	cards.Cards = badgeTestCards()
	t.Cleanup(func() { cards.Cards = old })

	a := newPlayer(t, s.DB, 0) // the initiator
	b := newPlayer(t, s.DB, 0) // the receiver

	// Three of four RWBY on the receiver's side, the missing Blake in the
	// offer; three of four JNPR on the initiator's side, the missing
	// Jaune in the request.
	for _, cardType := range []string{"weiss-schnee", "blake-belladonna", "yang-xiao-long"} {
		newTypedCard(t, s.DB, b.ID, cardType)
	}
	for _, cardType := range []string{"nora-valkyrie", "pyrrha-nikos", "lie-ren"} {
		newTypedCard(t, s.DB, a.ID, cardType)
	}
	ruby := newTypedCard(t, s.DB, a.ID, "ruby")
	jaune := newTypedCard(t, s.DB, b.ID, "jaune-arc")
	tr := insertOffer(t, s, a.ID, b.ID, []uuid.UUID{ruby}, []uuid.UUID{jaune}, 0, 0)

	trade, newBadges, err := s.Accept(t.Context(), tr.ID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if trade.Status != models.TradeAccepted {
		t.Errorf("status = %q, want accepted", trade.Status)
	}
	if len(newBadges) != 1 || newBadges[0].ID != "team-rwby" {
		t.Fatalf("Accept returned %v, want [team-rwby]", newBadges)
	}
	if owner(t, s, ruby) != b.ID || owner(t, s, jaune) != a.ID {
		t.Error("cards did not swap")
	}
	if !holdsBadge(t, s.DB, b.ID, "team-rwby") {
		t.Error("the receiver does not hold team-rwby")
	}
	if !holdsBadge(t, s.DB, a.ID, "team-jnpr") {
		t.Error("the initiator does not hold team-jnpr")
	}
}

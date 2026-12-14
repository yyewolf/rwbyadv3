package trades

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// idSeq keeps player ids unique when two are made in the same instant.
var idSeq atomic.Int64

var testNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// testDB opens the models over the disposable database TEST_DATABASE_URL
// points at, with the migrations applied.
func testDB(t *testing.T) *models.DB {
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
	return db
}

// fakeNotifier counts calls; accepts run concurrently in some tests.
type fakeNotifier struct {
	mu              sync.Mutex
	offered, closed int
}

func (f *fakeNotifier) Offered(context.Context, *models.Trade) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.offered++
}

func (f *fakeNotifier) Closed(context.Context, *models.Trade) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed++
}

func newService(t *testing.T) (*Service, *fakeNotifier) {
	t.Helper()
	n := &fakeNotifier{}
	return &Service{
		DB:           testDB(t),
		BackpackSize: 10,
		Now:          func() time.Time { return testNow },
		Notify:       n,
	}, n
}

// newPlayer makes a player with the given liens, removed with its trades and
// cards when the test ends.
func newPlayer(t *testing.T, db *models.DB, liens int64) *models.Player {
	t.Helper()
	ctx := t.Context()

	p := models.NewPlayer(strconv.FormatInt(time.Now().UnixNano()+idSeq.Add(1), 10), "trades-db-test")
	p.Liens = liens
	if err := db.Players.Insert(ctx, p); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Trades.Where(ant.Eq(&models.Trades.InitiatorID, p.ID)).Delete(ctx)
		_, _ = db.Trades.Where(ant.Eq(&models.Trades.ReceiverID, p.ID)).Delete(ctx)
		_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, p.ID)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Delete(ctx)
	})
	return p
}

// newCard gives the player a card.
func newCard(t *testing.T, db *models.DB, playerID string, available bool) uuid.UUID {
	t.Helper()
	ctx := t.Context()

	// The same seed as the other DB tests: whichever runs first writes it.
	cardType := &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}
	if _, err := db.CardTypes.Upsert(ctx, cardType, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}

	card := &models.Card{
		PlayerID:        playerID,
		CardType:        "ruby",
		Available:       available,
		Level:           10,
		IndividualValue: 50,
		Metadata:        models.CardMetadata{Location: "inventory"},
		OwnedAt:         time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	return card.ID
}

func TestCreateHappy(t *testing.T) {
	s, n := newService(t)
	a := newPlayer(t, s.DB, 500)
	b := newPlayer(t, s.DB, 0)
	mine := newCard(t, s.DB, a.ID, true)
	theirs := newCard(t, s.DB, b.ID, true)

	tr, err := s.Create(t.Context(), a.ID, b.ID, Offer{
		Give:      []uuid.UUID{mine},
		Get:       []uuid.UUID{theirs},
		GiveLiens: 100,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(t.Context(), tr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.TradePending {
		t.Errorf("status = %q, want pending", got.Status)
	}
	if want := testNow.Add(OfferLifetime); !got.ExpiresAt.Equal(want) {
		t.Errorf("expires at %v, want %v", got.ExpiresAt, want)
	}
	if got.InitiatorID != a.ID || got.ReceiverID != b.ID {
		t.Errorf("players = %s -> %s", got.InitiatorID, got.ReceiverID)
	}
	if len(got.OfferCards) != 1 || got.OfferCards[0] != mine.String() ||
		len(got.ReceiveCards) != 1 || got.ReceiveCards[0] != theirs.String() {
		t.Errorf("cards = %v / %v", got.OfferCards, got.ReceiveCards)
	}
	if got.OfferLiens != 100 || got.ReceiveLiens != 0 {
		t.Errorf("liens = %d / %d", got.OfferLiens, got.ReceiveLiens)
	}
	if n.offered != 1 {
		t.Errorf("Offered called %d times, want 1", n.offered)
	}

	pair, err := s.Pending(t.Context(), b.ID, a.ID)
	if err != nil || pair == nil || pair.ID != tr.ID {
		t.Errorf("Pending = %v, %v", pair, err)
	}
}

func TestCreateRejects(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, s *Service, a, b *models.Player) Offer
		self  bool
		want  error
	}{
		{
			name: "missing receiver",
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer {
				b.ID = "0"
				return Offer{GiveLiens: 1}
			},
			want: ErrNoPlayer,
		},
		{
			name: "self",
			self: true,
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer {
				return Offer{GiveLiens: 1}
			},
			want: ErrSelfTrade,
		},
		{
			name:  "empty",
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer { return Offer{} },
			want:  ErrEmptyOffer,
		},
		{
			name:  "negative liens",
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer { return Offer{GiveLiens: -1} },
			want:  ErrNegativeLiens,
		},
		{
			name: "too many cards on one side",
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer {
				var give []uuid.UUID
				for range MaxCardsPerSide + 1 {
					give = append(give, newCard(t, s.DB, a.ID, true))
				}
				return Offer{Give: give}
			},
			want: ErrTooManyCards,
		},
		{
			name: "sixth offer",
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer {
				for range MaxOpenTrades {
					c := newPlayer(t, s.DB, 0)
					if _, err := s.Create(t.Context(), a.ID, c.ID, Offer{GiveLiens: 1}); err != nil {
						t.Fatal(err)
					}
				}
				return Offer{GiveLiens: 1}
			},
			want: ErrTooManyOffers,
		},
		{
			name: "reverse pair open",
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer {
				if _, err := s.Create(t.Context(), b.ID, a.ID, Offer{GetLiens: 1}); err != nil {
					t.Fatal(err)
				}
				return Offer{GiveLiens: 1}
			},
			want: ErrPairOpen,
		},
		{
			name: "give a card that is not yours",
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer {
				return Offer{Give: []uuid.UUID{newCard(t, s.DB, b.ID, true)}}
			},
			want: ErrNotYourCard,
		},
		{
			name: "get a card that is not theirs",
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer {
				return Offer{Get: []uuid.UUID{newCard(t, s.DB, a.ID, true)}}
			},
			want: ErrTheirCard,
		},
		{
			name: "busy card",
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer {
				return Offer{Give: []uuid.UUID{newCard(t, s.DB, a.ID, false)}}
			},
			want: ErrCardBusy,
		},
		{
			name: "not enough liens",
			setup: func(t *testing.T, s *Service, a, b *models.Player) Offer {
				return Offer{GiveLiens: 1001}
			},
			want: ErrNotEnoughLiens,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, n := newService(t)
			a := newPlayer(t, s.DB, 1000)
			b := newPlayer(t, s.DB, 0)
			o := tc.setup(t, s, a, b)
			n.offered = 0

			to := b.ID
			if tc.self {
				to = a.ID
			}
			_, err := s.Create(t.Context(), a.ID, to, o)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if n.offered != 0 {
				t.Errorf("Offered called on a rejected offer")
			}
			if FriendlyError(err) == "" {
				t.Errorf("no friendly message for %v", err)
			}
		})
	}
}

func TestCreateIgnoresExpired(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 100)
	b := newPlayer(t, s.DB, 0)

	// Five offers that ran out an hour ago, one of them to b.
	past := &models.Trade{
		InitiatorID: a.ID,
		Status:      models.TradePending,
		ExpiresAt:   testNow.Add(-time.Hour),
		OfferLiens:  1,
	}
	for i := range MaxOpenTrades {
		past.ReceiverID = newPlayer(t, s.DB, 0).ID
		if i == 0 {
			past.ReceiverID = b.ID
		}
		row := *past
		if err := s.DB.Trades.Insert(t.Context(), &row); err != nil {
			t.Fatal(err)
		}
	}

	if p, err := s.Pending(t.Context(), a.ID, b.ID); err != nil || p != nil {
		t.Fatalf("Pending = %v, %v; want none", p, err)
	}
	if _, err := s.Create(t.Context(), a.ID, b.ID, Offer{GiveLiens: 10}); err != nil {
		t.Fatalf("create over expired offers: %v", err)
	}
}

func TestGetReportsExpired(t *testing.T) {
	s, _ := newService(t)
	a := newPlayer(t, s.DB, 100)
	b := newPlayer(t, s.DB, 0)

	row := &models.Trade{
		InitiatorID: a.ID, ReceiverID: b.ID, Status: models.TradePending,
		ExpiresAt: testNow.Add(-time.Second),
	}
	if err := s.DB.Trades.Insert(t.Context(), row); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(t.Context(), row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.TradeExpired || IsOpen(got, testNow) {
		t.Errorf("status = %q, open = %v", got.Status, IsOpen(got, testNow))
	}
}

// Crossing offers between the same two players: exactly one is created, the
// other is refused, and neither deadlocks.
func TestCreateCrossingPairOnce(t *testing.T) {
	s, _ := newService(t)

	for range 20 {
		a := newPlayer(t, s.DB, 100)
		b := newPlayer(t, s.DB, 100)

		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, pair := range [][2]string{{a.ID, b.ID}, {b.ID, a.ID}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = s.Create(context.Background(), pair[0], pair[1], Offer{GiveLiens: 1})
			}()
		}
		wg.Wait()

		ok, open := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case errors.Is(err, ErrPairOpen):
				open++
			default:
				t.Fatalf("unexpected error: %v", err)
			}
		}
		if ok != 1 || open != 1 {
			t.Fatalf("created %d, refused %d; want 1 and 1", ok, open)
		}
	}
}

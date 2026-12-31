package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// The most one gift to everyone holds, per player: far less than to a single
// player, since taking it back means going player by player.
const (
	MaxGiftAmount = 1_000_000
	MaxGiftBoxes  = 10
)

// Gift is the same thing for every player, and the job that hands it out.
// Its id is on every row it writes, so no player gets it twice however often
// the job is retried or the form is sent.
type Gift struct {
	ID uuid.UUID `json:"id"`
	// At is when it was given: players who begin later get nothing.
	At time.Time `json:"at"`
	// ActiveDays keeps it to who played in the last days; 0 is everyone.
	ActiveDays int `json:"active_days"`

	// What is liens, dust or boxes.
	What   string             `json:"what"`
	Amount int64              `json:"amount"`
	Box    models.LootBoxType `json:"box,omitempty"`
	CardID string             `json:"card,omitempty"`
	SetID  string             `json:"set,omitempty"`
}

// Kind names the job.
func (Gift) Kind() string { return "admin_gift" }

func (g Gift) boxes() Boxes {
	return Boxes{Type: g.Box, Amount: g.Amount, CardID: g.CardID, SetID: g.SetID}
}

func (g Gift) check() error {
	if g.ID == (uuid.UUID{}) {
		return Refused("Reload the page and try again.")
	}
	if g.ActiveDays < 0 {
		return Refused("Unknown group of players.")
	}
	switch g.What {
	case "liens", "dust":
		return checkAmount(g.Amount, MaxGiftAmount)
	case "boxes":
		if err := checkAmount(g.Amount, MaxGiftBoxes); err != nil {
			return err
		}
		return g.boxes().checkGift()
	default:
		return Refused("This cannot be given to everyone.")
	}
}

func (g Gift) String() string {
	switch g.What {
	case "boxes":
		return g.boxes().String()
	case "dust":
		return fmt.Sprintf("%d Dust crystals", g.Amount)
	default:
		return fmt.Sprintf("%d liens", g.Amount)
	}
}

// Recipients are the ids of the players a gift goes to.
func (s *Service) Recipients(ctx context.Context, at time.Time, activeDays int) ([]string, error) {
	players, err := s.deps.DB.Players.
		Where(ant.Lte(&models.Players.CreatedAt, at)).
		OrderBy(&models.Players.ID).
		All(ctx)
	if err != nil {
		return nil, err
	}

	var active map[string]bool
	if activeDays > 0 {
		days, err := s.deps.DB.PlayerDays.
			Where(ant.Gt(&models.PlayerDays.Day, at.UTC().AddDate(0, 0, -activeDays))).
			All(ctx)
		if err != nil {
			return nil, err
		}
		active = make(map[string]bool, len(days))
		for _, d := range days {
			active[d.PlayerID] = true
		}
	}

	ids := make([]string, 0, len(players))
	for _, p := range players {
		if active == nil || active[p.ID] {
			ids = append(ids, p.ID)
		}
	}
	return ids, nil
}

// GiveEveryone records the gift and queues the job that hands it out. The
// same gift sent again changes nothing.
func (s *Service) GiveEveryone(ctx context.Context, adminID, reason string, g Gift) (string, error) {
	g.At = time.Now()
	if err := g.check(); err != nil {
		return "", err
	}
	if s.deps.Jobs == nil {
		return "", errors.New("admin: a gift to everyone needs the job queue")
	}
	ids, err := s.Recipients(ctx, g.At, g.ActiveDays)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", Refused("No player matches.")
	}

	// The row is about nobody else, so the admin stands on both sides; their
	// lock makes a second click wait and find the first.
	a := Action{AdminID: adminID, PlayerID: adminID, Reason: reason}
	if _, err := s.act(ctx, &a, func(tx *models.DB, _ *models.Player) error {
		sent, err := tx.Events.Where(ant.Eq(&models.Events.RefID, new(g.ID.String()))).Exists(ctx)
		if err != nil {
			return err
		}
		if sent {
			return Refused("This gift is already on its way.")
		}

		data := map[string]any{"what": "give_everyone", "gift": g.What, "amount": g.Amount, "players": len(ids)}
		if g.What == "boxes" {
			for k, v := range g.boxes().data() {
				data[k] = v
			}
		}
		if g.ActiveDays > 0 {
			data["active_days"] = g.ActiveDays
		}
		if err := a.record(ctx, tx, ledger.KindAdminOther, data, ledger.WithRef(g.ID.String())); err != nil {
			return err
		}
		// Last, so a gift that could not be queued is not recorded either.
		_, err = s.deps.Jobs.Insert(ctx, g, nil)
		return err
	}); err != nil {
		return "", err
	}

	a.log("give_everyone", "gift", g, "players", len(ids))
	return fmt.Sprintf("Giving %s to %d players. It can take a few minutes.", g, len(ids)), nil
}

// giveOne hands the gift to one player in a transaction of its own, so a long
// gift never holds the whole game up. It reports whether they got it now:
// false when they already had it.
func (s *Service) giveOne(ctx context.Context, g Gift, playerID string) (bool, error) {
	given := false
	err := s.deps.DB.Tx(ctx, func(tx *models.DB) error {
		given = false
		_, err := tx.Players.Where(ant.Eq(&models.Players.ID, playerID)).ForUpdate().Single(ctx)
		if models.IsNotFound(err) {
			return nil // erased meanwhile
		}
		if err != nil {
			return err
		}

		// The admin's own give_everyone row carries the id too.
		ref := g.ID.String()
		had, err := tx.Events.Where(
			ant.Eq(&models.Events.RefID, &ref),
			ant.Eq(&models.Events.PlayerID, playerID),
			ant.Ne(&models.Events.Kind, string(ledger.KindAdminOther)),
		).Exists(ctx)
		if err != nil || had {
			return err
		}

		given = true
		switch g.What {
		case "liens":
			return ledger.Liens(ctx, tx, playerID, g.Amount, ledger.SourceAdmin, ledger.WithRef(ref))
		case "dust":
			return ledger.Dust(ctx, tx, playerID, g.Amount, ledger.SourceAdmin, ledger.WithRef(ref))
		default:
			return g.boxes().give(ctx, tx, playerID, ledger.WithRef(ref))
		}
	})
	return given && err == nil, err
}

// giftWorker hands a gift out. A run that stops halfway is retried and goes
// on with the players still missing it.
type giftWorker struct {
	river.WorkerDefaults[Gift]
	admin *Service
}

// Timeout leaves room for every player; River's own default is a minute.
func (*giftWorker) Timeout(*river.Job[Gift]) time.Duration { return 30 * time.Minute }

func (w *giftWorker) Work(ctx context.Context, job *river.Job[Gift]) error {
	ids, err := w.admin.Recipients(ctx, job.Args.At, job.Args.ActiveDays)
	if err != nil {
		return err
	}

	var given, failed int
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		ok, err := w.admin.giveOne(ctx, job.Args, id)
		if err != nil {
			slog.Error("admin gift: a player did not get it", "err", err, "gift", job.Args.ID, "player_id", id)
			failed++
		}
		if ok {
			given++
		}
	}
	slog.Info("admin gift handed out", "gift", job.Args.ID, "given", given, "failed", failed)
	if failed > 0 {
		return fmt.Errorf("admin gift: %d players did not get it", failed)
	}
	return nil
}

// RegisterWorkers adds the worker that hands the gifts out.
func (s *Service) RegisterWorkers(workers *river.Workers) {
	river.AddWorker(workers, &giftWorker{admin: s})
}

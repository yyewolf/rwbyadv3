// Package admin is what bot administrators may do to a player: give liens,
// Dust crystals, boxes, cards, experience, badges and the veteran pack, take
// most of them back, edit cards, fix or suspend an account, call its sales off
// and give something to everyone. Every action and its admin.* ledger row
// are written in one transaction, so nothing moves without a row saying which
// admin moved it and why. The callers check who is an admin.
package admin

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/market"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

// The most one grant may give. They catch a slipped digit, and keep a grant
// a short transaction: experience is applied level by level and boxes are
// one row each.
const (
	MaxAmount = 1_000_000_000
	MaxBoxes  = 100
)

// Refused is a grant that cannot be given: nothing was written, and the
// message tells the admin why.
type Refused string

func (r Refused) Error() string { return string(r) }

// maxReason keeps a reason a note, in characters.
const maxReason = 200

// Deps is what the service reads. Nil Jobs (tests) skips the messages to the
// player, and with them the rewards of a level gained.
type Deps struct {
	DB     *models.DB
	Jobs   *jobs.Client
	Config *env.Config
	Market *market.Service
}

// Service acts on players for the admins.
type Service struct {
	deps Deps
}

// New builds the service.
func New(deps Deps) *Service { return &Service{deps: deps} }

// Action is who acts on whom, and why. The reason is optional and lands in
// the action's ledger row; the player never sees it.
type Action struct {
	AdminID  string
	PlayerID string
	Reason   string

	// Tell sends the player a DM about what they were given, with Note, the
	// admin's own words, in it. Only gifts read them.
	Tell bool
	Note string
}

// record writes the admin.* row of the action. It carries zero deltas: what
// moved is in the rows of the move itself.
func (a Action) record(ctx context.Context, tx *models.DB, kind ledger.Kind, data map[string]any, opts ...ledger.Opt) error {
	if a.Reason != "" {
		data["reason"] = a.Reason
	}
	if a.Tell {
		data["told"] = true
		if a.Note != "" {
			data["note"] = a.Note
		}
	}
	ev := ledger.Event{
		Kind:          kind,
		Source:        ledger.SourceAdmin,
		PlayerID:      a.PlayerID,
		OtherPlayerID: a.AdminID,
		Data:          data,
	}
	for _, opt := range opts {
		opt(&ev)
	}
	return ledger.Record(ctx, tx, ev)
}

// log leaves a trace of the action in the logs, beside its ledger row.
func (a Action) log(what string, details ...any) {
	slog.Info("admin action",
		append([]any{"admin_id", a.AdminID, "target", a.PlayerID, "action", what}, details...)...)
}

func (a *Action) check() error {
	a.Reason = strings.TrimSpace(a.Reason)
	if utf8.RuneCountInString(a.Reason) > maxReason {
		return Refused(fmt.Sprintf("Keep the reason under %d characters.", maxReason))
	}
	a.Note = strings.TrimSpace(a.Note)
	if a.Tell && utf8.RuneCountInString(a.Note) > maxNote {
		return Refused(fmt.Sprintf("Keep the message under %d characters.", maxNote))
	}
	return nil
}

// act runs do on the locked player in one transaction. The lock keeps an
// admin's write from overwriting what the player earns or spends meanwhile.
// It returns models.ErrNoPlayer when the player has not begun the game.
func (s *Service) act(ctx context.Context, a *Action, do func(tx *models.DB, player *models.Player) error) (*models.Player, error) {
	if err := a.check(); err != nil {
		return nil, err
	}

	var player *models.Player
	err := s.deps.DB.Tx(ctx, func(tx *models.DB) error {
		var err error
		player, err = tx.Players.Where(ant.Eq(&models.Players.ID, a.PlayerID)).ForUpdate().Single(ctx)
		if models.IsNotFound(err) {
			return models.ErrNoPlayer
		}
		if err != nil {
			return err
		}
		return do(tx, player)
	})
	if err != nil {
		return nil, err
	}
	return player, nil
}

func checkAmount(amount, most int64) error {
	if amount < 1 || amount > most {
		return Refused(fmt.Sprintf("The amount must be between 1 and %d.", most))
	}
	return nil
}

// GiveLiens adds liens to a player's wallet and says what it did.
func (s *Service) GiveLiens(ctx context.Context, a Action, amount int64) (string, error) {
	if err := checkAmount(amount, MaxAmount); err != nil {
		return "", err
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		if err := ledger.Liens(ctx, tx, player.ID, amount, ledger.SourceAdmin, ledger.WithOther(a.AdminID)); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminGiveLiens, map[string]any{"amount": amount})
	})
	if err != nil {
		return "", err
	}

	a.log("give_liens", "amount", amount)
	return fmt.Sprintf("Gave %d liens to %s.", amount, player.Username) +
		s.tell(a, player, fmt.Sprintf("%dⱠ", amount), ""), nil
}

// GiveDust adds Dust crystals to a player's balance and says what it did.
func (s *Service) GiveDust(ctx context.Context, a Action, amount int64) (string, error) {
	if err := checkAmount(amount, MaxAmount); err != nil {
		return "", err
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		if err := ledger.Dust(ctx, tx, player.ID, amount, ledger.SourceAdmin, ledger.WithOther(a.AdminID)); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminGiveDust, map[string]any{"amount": amount})
	})
	if err != nil {
		return "", err
	}

	a.log("give_dust", "amount", amount)
	return fmt.Sprintf("Gave %d Dust crystals to %s.", amount, player.Username) +
		s.tell(a, player, fmt.Sprintf("%d Dust crystals", amount), ""), nil
}

// TakeLiens takes liens out of a player's wallet. It never goes below zero,
// and leaves what their bids hold alone.
func (s *Service) TakeLiens(ctx context.Context, a Action, amount int64) (string, error) {
	if err := checkAmount(amount, MaxAmount); err != nil {
		return "", err
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		if player.Liens < amount {
			return Refused(fmt.Sprintf("%s only has %d liens in their wallet.", player.Username, player.Liens))
		}
		if err := ledger.Liens(ctx, tx, player.ID, -amount, ledger.SourceAdmin, ledger.WithOther(a.AdminID)); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{"what": "take_liens", "amount": amount})
	})
	if err != nil {
		return "", err
	}

	a.log("take_liens", "amount", amount)
	return fmt.Sprintf("Took %d liens from %s.", amount, player.Username), nil
}

// TakeDust takes Dust crystals from a player, never below zero.
func (s *Service) TakeDust(ctx context.Context, a Action, amount int64) (string, error) {
	if err := checkAmount(amount, MaxAmount); err != nil {
		return "", err
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		if player.Dust < amount {
			return Refused(fmt.Sprintf("%s only has %d Dust crystals.", player.Username, player.Dust))
		}
		if err := ledger.Dust(ctx, tx, player.ID, -amount, ledger.SourceAdmin, ledger.WithOther(a.AdminID)); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{"what": "take_dust", "amount": amount})
	})
	if err != nil {
		return "", err
	}

	a.log("take_dust", "amount", amount)
	return fmt.Sprintf("Took %d Dust crystals from %s.", amount, player.Username), nil
}

// GiveXP adds player experience and says what it did. Levels gained this way
// pay their usual rewards.
func (s *Service) GiveXP(ctx context.Context, a Action, amount int64) (string, error) {
	if err := checkAmount(amount, MaxAmount); err != nil {
		return "", err
	}

	var levelBefore int64
	var levelUp bool
	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		levelBefore = player.Level
		levelUp = player.GiveXP(amount)
		if err := tx.UpdatePlayer(ctx, player.ID,
			ant.Set(&models.Players.ExperiencePoints, player.ExperiencePoints),
			ant.Set(&models.Players.ExperiencePointsThreshold, player.ExperiencePointsThreshold),
			ant.Set(&models.Players.Level, player.Level),
		); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{"what": "give_xp", "amount": amount})
	})
	if err != nil {
		return "", err
	}

	if levelUp && s.deps.Jobs != nil {
		notifications.DispatchPlayerLevelUp(s.deps.Jobs, player, levelBefore)
	}

	a.log("give_xp", "amount", amount)
	return fmt.Sprintf("Gave %d XP to %s (level %d).", amount, player.Username, player.Level) +
		s.tell(a, player, fmt.Sprintf("%d XP", amount), ""), nil
}

// grantedBadge resolves a badge admins handle. Earned badges come from play
// and would come back with the next card, so they are refused.
func grantedBadge(id string) (badges.Badge, error) {
	badge, ok := badges.Get(id)
	if !ok {
		return badge, Refused("Unknown badge.")
	}
	if badge.Kind != badges.KindGranted {
		return badge, Refused(fmt.Sprintf("The %s badge is earned by playing: it cannot be given or taken.", badge.Name))
	}
	return badge, nil
}

// GiveBadge awards a granted badge, and only the badge: the veteran pack is
// GiveVeteranPack. A badge the player holds is refused.
func (s *Service) GiveBadge(ctx context.Context, a Action, badgeID string) (string, error) {
	badge, err := grantedBadge(badgeID)
	if err != nil {
		return "", err
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		newly, err := badges.Award(ctx, tx, ledger.SourceAdmin, player.ID, badgeID, time.Now())
		if err != nil {
			return err
		}
		if !newly {
			return Refused(fmt.Sprintf("%s already has the %s badge.", player.Username, badge.Name))
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{"what": "give_badge", "badge": badgeID})
	})
	if err != nil {
		return "", err
	}

	a.log("give_badge", "badge", badgeID)
	return fmt.Sprintf("Gave the %s badge to %s.", badge.Name, player.Username) +
		s.tell(a, player, fmt.Sprintf("%s %s badge", badge.Emoji, badge.Name), ""), nil
}

// TakeBadge removes a granted badge.
func (s *Service) TakeBadge(ctx context.Context, a Action, badgeID string) (string, error) {
	badge, err := grantedBadge(badgeID)
	if err != nil {
		return "", err
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		n, err := tx.PlayerBadges.Where(
			ant.Eq(&models.PlayerBadges.PlayerID, player.ID),
			ant.Eq(&models.PlayerBadges.BadgeID, badgeID),
		).Delete(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return Refused(fmt.Sprintf("%s does not have the %s badge.", player.Username, badge.Name))
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{"what": "take_badge", "badge": badgeID})
	})
	if err != nil {
		return "", err
	}

	a.log("take_badge", "badge", badgeID)
	return fmt.Sprintf("Took the %s badge from %s.", badge.Name, player.Username), nil
}

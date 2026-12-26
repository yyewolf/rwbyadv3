package boxes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
	"github.com/yyewolf/rwbyadv3/web/views"
)

// pullRarity is the rarity a pull starts at: only Legendary and Collector
// pulls are announced.
const pullRarity = 4

// OpenBody is one open request: the shelf row to open from and how many.
// Count is 1, 10 (a bulk open) or -1 (open all the bulk boxes).
type OpenBody struct {
	Kind  string `json:"kind"`
	Count int    `json:"count" enum:"1,10,-1"`
	// Instance is the Activity instance the open runs in: a /open launch
	// of it names the channel to announce pulls in.
	Instance string `json:"instance,omitempty" maxLength:"64"`
}

type OpenInput struct {
	Body OpenBody
}

// OpenedCard is one card an open produced.
type OpenedCard struct {
	ID       string  `json:"id"`
	CardType string  `json:"cardType"`
	Name     string  `json:"name"`
	Rarity   int     `json:"rarity"`
	IV       float64 `json:"iv"`
}

// Opened is what an open run produced.
type Opened struct {
	// Cards is in opening order; the client sorts them for display.
	Cards []OpenedCard `json:"cards"`
	// Left counts the boxes of the bulk set the backpack could not take.
	Left int `json:"left"`
	// NewBadges lists the badges the run newly earned, always a list so
	// the Activity can read its length: each is a line after the flips.
	NewBadges []views.BadgeView `json:"newBadges"`
}

// Open opens loot boxes: one box of a shelf row, or a bulk open of the
// classic and rare boxes. A Legendary or Collector pull is announced in
// the channel the player ran /open from, outside the open itself: an
// announcement that fails is logged, never returned.
func (h *BoxesApiHandler) Open(ctx context.Context, in *OpenInput) (*api.Output[Opened], error) {
	me := session.GetSessionFromContext(ctx).PlayerID

	res, err := h.open(ctx, h.deps.DB, lootbox.OpenRequest{
		Rand:         h.deps.Rand,
		PlayerID:     me,
		Kind:         lootbox.Kind(in.Body.Kind),
		Count:        in.Body.Count,
		BackpackSize: h.deps.Config.App.BackpackSize,
		Now:          time.Now(),
	})
	switch {
	case errors.Is(err, lootbox.ErrNoBox):
		return nil, api.NewStatusError(http.StatusConflict, api.ErrorConflict, "You don't have any more of these loot boxes")
	case errors.Is(err, lootbox.ErrNoSlots):
		return nil, api.NewStatusError(http.StatusConflict, api.ErrorConflict, "Your backpack is full")
	case err != nil:
		return nil, HandleErrorJson(err, "Failed to open your loot boxes")
	}

	out := Opened{
		Cards:     make([]OpenedCard, 0, len(res.Cards)),
		Left:      res.Left,
		NewBadges: views.BadgesAs(res.NewBadges),
	}
	for _, c := range res.Cards {
		out.Cards = append(out.Cards, OpenedCard{
			ID:       c.ID.String(),
			CardType: c.CardType,
			Name:     cardName(c.CardType),
			Rarity:   c.Rarity,
			IV:       c.IndividualValue,
		})
	}

	// The public stats feed learns of the open now that its transaction
	// has committed. A nil feed (tests) is a no-op.
	h.deps.Pulls.Publish(res.Cards)

	h.announcePulls(ctx, in.Body.Instance, me, res.Cards)

	return api.OK(out), nil
}

// cardName is a card type's display name, falling back to the type id the
// library does not know.
func cardName(cardType string) string {
	if def := cards.Cards[cardType]; def != nil {
		return def.Name
	}
	return cardType
}

// announcePulls posts one message per Legendary or Collector pull of an
// open in the channel the player's /open launch of the instance ran in. The
// client names its instance only: the channel comes from the launch in the
// database, and only the player's own launch is read. Everything here runs
// outside the open: a failure is logged, never returned.
func (h *BoxesApiHandler) announcePulls(ctx context.Context, instanceID, playerID string, opened []*models.Card) {
	if !anyPull(opened) {
		return
	}

	channelID, err := h.deps.DB.BoxAnnounceChannel(ctx, instanceID, playerID)
	if err != nil {
		slog.Error("error reading the box announcement channel", "err", err)
		return
	}
	if channelID == "" {
		return
	}

	username := h.username(ctx, playerID)
	for _, text := range pullAnnouncements(username, opened) {
		if err := h.announce.Announce(ctx, channelID, text); err != nil {
			slog.Error("error announcing a pull", "err", err)
		}
	}
}

// anyPull reports whether one open produced a Legendary or Collector.
func anyPull(opened []*models.Card) bool {
	for _, c := range opened {
		if c.Rarity >= pullRarity {
			return true
		}
	}
	return false
}

// pullAnnouncements is the text of one message per Legendary or Collector
// pull of an open, in opening order. The tier name is the card's own
// rarity string: ♧ Legendary and ☆ Collector.
func pullAnnouncements(username string, opened []*models.Card) []string {
	var out []string
	for _, c := range opened {
		if c.Rarity < pullRarity {
			continue
		}
		out = append(out, fmt.Sprintf("%s pulled a %s %s!", username, c.RarityString(), cardName(c.CardType)))
	}
	return out
}

// username is a player's display name for an announcement; a player the
// database lost is announced as someone.
func (h *BoxesApiHandler) username(ctx context.Context, playerID string) string {
	p, err := h.deps.DB.Players.Where(ant.Eq(&models.Players.ID, playerID)).Single(ctx)
	if err != nil {
		slog.Error("error loading the pulling player", "err", err)
		return "someone"
	}
	return p.Username
}

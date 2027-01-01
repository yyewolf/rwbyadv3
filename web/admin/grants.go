package admin

import (
	"context"
	"errors"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	"github.com/yyewolf/rwbyadv3/internal/admin"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/hunts"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// Handler serves the actions of the administration panel.
type Handler struct {
	admin *admin.Service
	hunts *hunts.Service
}

// NewHandler registers the actions on the huma API, behind Guard.
func NewHandler(deps *deps.Deps, humaAPI huma.API) {
	h := &Handler{admin: admin.New(admin.Deps{DB: deps.DB, Jobs: deps.Jobs, Config: deps.Config, Market: deps.Market}), hunts: &hunts.Service{DB: deps.DB, Jobs: deps.Jobs}}

	g := huma.NewGroup(humaAPI, "/apis/admin")
	guard := Guard(g, deps.Config, "Admin")

	huma.Get(g, "/options", h.options, guard)
	huma.Get(g, "/card-stats", h.cardStats, guard)

	const player = "/players/{playerId}"
	huma.Post(g, player+"/liens", h.giveLiens, guard)
	huma.Post(g, player+"/dust", h.giveDust, guard)
	huma.Post(g, player+"/xp", h.giveXP, guard)
	huma.Post(g, player+"/boxes", h.giveBoxes, guard)
	huma.Post(g, player+"/badges", h.giveBadge, guard)
	huma.Post(g, player+"/veteran-pack", h.giveVeteranPack, guard)

	huma.Get(g, player+"/boxes", h.shelf, guard)
	huma.Post(g, player+"/take/liens", h.takeLiens, guard)
	huma.Post(g, player+"/take/dust", h.takeDust, guard)
	huma.Post(g, player+"/take/boxes", h.takeBoxes, guard)
	huma.Post(g, player+"/take/badges", h.takeBadge, guard)

	huma.Get(g, player+"/cards", h.cards, guard)
	huma.Post(g, player+"/cards", h.giveCard, guard)
	huma.Post(g, player+"/cards/{cardId}", h.editCard, guard)
	huma.Post(g, player+"/cards/{cardId}/remove", h.removeCard, guard)

	huma.Get(g, player+"/account", h.account, guard)
	huma.Post(g, player+"/limits/reset", h.resetLimits, guard)
	huma.Post(g, player+"/dungeons/refill", h.refillDungeons, guard)
	huma.Post(g, player+"/backpack", h.setBackpack, guard)
	huma.Post(g, player+"/boost", h.giveBoost, guard)
	huma.Post(g, player+"/suspend", h.suspend, guard)
	huma.Post(g, player+"/unsuspend", h.unsuspend, guard)
	huma.Post(g, player+"/listings/{saleId}/cancel", h.cancelListing, guard)
	huma.Post(g, player+"/auctions/{saleId}/cancel", h.cancelAuction, guard)

	huma.Get(g, "/everyone", h.recipients, guard)
	huma.Post(g, "/everyone", h.giveEveryone, guard)

	huma.Get(g, "/hunts", h.listHunts, guard)
	huma.Post(g, "/hunts", h.createHunt, guard)
	huma.Post(g, "/hunts/{huntId}/goals", h.setHuntGoals, guard)
	huma.Post(g, "/hunts/{huntId}/skip", h.skipHuntPhase, guard)
	huma.Post(g, "/hunts/{huntId}/cancel", h.cancelHunt, guard)
}

func (h *Handler) options(context.Context, *struct{}) (*api.Output[admin.Options], error) {
	return api.OK(admin.GrantOptions()), nil
}

// done says what an action did, for the panel to show.
type done struct {
	Message string `json:"message"`
}

// Target is the player an action is about. Like the other shared parts of
// the inputs it is exported because huma skips unexported embedded structs.
type Target struct {
	PlayerID string `path:"playerId" doc:"The player's Discord id"`
}

// Why is the note every action takes.
type Why struct {
	Reason string `json:"reason,omitempty" doc:"Why, for the log"`
}

// Notice is the DM an admin may send with a gift.
type Notice struct {
	Tell bool   `json:"tell,omitempty" doc:"Send the player a DM about it"`
	Note string `json:"note,omitempty" doc:"The admin's words in that DM"`
}

type amountInput struct {
	Target
	Body struct {
		Why
		Amount int64 `json:"amount" doc:"How much"`
	}
}

type giveAmountInput struct {
	Target
	Body struct {
		Why
		Notice
		Amount int64 `json:"amount" doc:"How much"`
	}
}

// BoxesBody is the boxes an action moves.
type BoxesBody struct {
	Type   string `json:"type" doc:"classic, rare or special"`
	Amount int64  `json:"amount" doc:"How many boxes"`
	Card   string `json:"card,omitempty" doc:"The card special boxes yield"`
	Set    string `json:"set,omitempty" doc:"The set special boxes roll from"`
}

func (b BoxesBody) boxes() admin.Boxes {
	return admin.Boxes{
		Type:   models.LootBoxType(b.Type),
		Amount: b.Amount,
		CardID: b.Card,
		SetID:  b.Set,
	}
}

type boxesInput struct {
	Target
	Body struct {
		Why
		BoxesBody
	}
}

type giveBoxesInput struct {
	Target
	Body struct {
		Why
		Notice
		BoxesBody
	}
}

type badgeInput struct {
	Target
	Body struct {
		Why
		Badge string `json:"badge" doc:"The id of a granted badge"`
	}
}

type giveBadgeInput struct {
	Target
	Body struct {
		Why
		Notice
		Badge string `json:"badge" doc:"The id of a granted badge"`
	}
}

type packInput struct {
	Target
	Body struct {
		Why
		Set   string `json:"set,omitempty" doc:"The special box's team; the imported one when empty"`
		Again bool   `json:"again,omitempty" doc:"Give it even to a player who had it"`
	}
}

// action is who asks for what: Guard let nobody but an admin through.
func action(ctx context.Context, t Target, w Why) admin.Action {
	return admin.Action{
		AdminID:  websession.GetSessionFromContext(ctx).PlayerID,
		PlayerID: t.PlayerID,
		Reason:   w.Reason,
	}
}

// gift is an action whose player may be told about it.
func gift(ctx context.Context, t Target, w Why, n Notice) admin.Action {
	a := action(ctx, t, w)
	a.Tell, a.Note = n.Tell, n.Note
	return a
}

// failure is the response of an action that did not happen.
func failure(err error) error {
	var refused admin.Refused
	switch {
	case errors.As(err, &refused):
		return api.BadRequest(refused.Error())
	case errors.Is(err, models.ErrNoPlayer):
		return api.NotFound("This player has not started their adventure yet.")
	default:
		slog.Error("admin: an action failed", "err", err)
		return api.InternalError("Something went wrong, nothing was changed.")
	}
}

// answer turns an action's outcome into its response.
func answer(message string, err error) (*api.Output[done], error) {
	if err != nil {
		return nil, failure(err)
	}
	return api.OK(done{Message: message}), nil
}

func (h *Handler) giveLiens(ctx context.Context, in *giveAmountInput) (*api.Output[done], error) {
	return answer(h.admin.GiveLiens(ctx, gift(ctx, in.Target, in.Body.Why, in.Body.Notice), in.Body.Amount))
}

func (h *Handler) giveDust(ctx context.Context, in *giveAmountInput) (*api.Output[done], error) {
	return answer(h.admin.GiveDust(ctx, gift(ctx, in.Target, in.Body.Why, in.Body.Notice), in.Body.Amount))
}

func (h *Handler) giveXP(ctx context.Context, in *giveAmountInput) (*api.Output[done], error) {
	return answer(h.admin.GiveXP(ctx, gift(ctx, in.Target, in.Body.Why, in.Body.Notice), in.Body.Amount))
}

func (h *Handler) giveBoxes(ctx context.Context, in *giveBoxesInput) (*api.Output[done], error) {
	return answer(h.admin.GiveBoxes(ctx, gift(ctx, in.Target, in.Body.Why, in.Body.Notice), in.Body.boxes()))
}

func (h *Handler) giveBadge(ctx context.Context, in *giveBadgeInput) (*api.Output[done], error) {
	return answer(h.admin.GiveBadge(ctx, gift(ctx, in.Target, in.Body.Why, in.Body.Notice), in.Body.Badge))
}

func (h *Handler) giveVeteranPack(ctx context.Context, in *packInput) (*api.Output[done], error) {
	return answer(h.admin.GiveVeteranPack(ctx, action(ctx, in.Target, in.Body.Why), in.Body.Set, in.Body.Again))
}

func (h *Handler) takeLiens(ctx context.Context, in *amountInput) (*api.Output[done], error) {
	return answer(h.admin.TakeLiens(ctx, action(ctx, in.Target, in.Body.Why), in.Body.Amount))
}

func (h *Handler) takeDust(ctx context.Context, in *amountInput) (*api.Output[done], error) {
	return answer(h.admin.TakeDust(ctx, action(ctx, in.Target, in.Body.Why), in.Body.Amount))
}

func (h *Handler) takeBoxes(ctx context.Context, in *boxesInput) (*api.Output[done], error) {
	return answer(h.admin.TakeBoxes(ctx, action(ctx, in.Target, in.Body.Why), in.Body.boxes()))
}

func (h *Handler) takeBadge(ctx context.Context, in *badgeInput) (*api.Output[done], error) {
	return answer(h.admin.TakeBadge(ctx, action(ctx, in.Target, in.Body.Why), in.Body.Badge))
}

// shelfItem is how many unopened boxes of one kind a player has.
type shelfItem struct {
	Type   string `json:"type"`
	Card   string `json:"card"`
	Set    string `json:"set"`
	Amount int64  `json:"amount"`
}

func (h *Handler) shelf(ctx context.Context, in *Target) (*api.Output[[]shelfItem], error) {
	shelf, err := h.admin.Shelf(ctx, in.PlayerID)
	if err != nil {
		return nil, failure(err)
	}
	items := make([]shelfItem, len(shelf))
	for i, b := range shelf {
		items[i] = shelfItem{Type: string(b.Type), Card: b.CardID, Set: b.SetID, Amount: b.Amount}
	}
	return api.OK(items), nil
}

package admin

import (
	"context"
	"time"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/admin"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// saleItem is a card a player has on the market. Price is a listing's price
// or an auction's highest bid, 0 without one.
type saleItem struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Grimm  bool       `json:"grimm"`
	Rarity int        `json:"rarity"`
	Level  int64      `json:"level"`
	Price  int64      `json:"price"`
	EndsAt *time.Time `json:"endsAt" doc:"When an auction ends; null on a listing"`
}

func newSale(id uuid.UUID, card *models.Card, price int64, endsAt *time.Time) saleItem {
	item := saleItem{
		ID: id.String(), Name: card.CardType, Grimm: card.IsGrimm(),
		Rarity: card.Rarity, Level: card.Level, Price: price, EndsAt: endsAt,
	}
	if def := cards.Cards[card.CardType]; def != nil {
		item.Name = def.Name
	}
	return item
}

// rewardsToday is how much of each daily cap a player used.
type rewardsToday struct {
	Duels  int `json:"duels"`
	Grimm  int `json:"grimm"`
	Arenas int `json:"arenas"`
	Chat   int `json:"chat"`
	Drops  int `json:"drops"`
}

type accountView struct {
	BackpackLevel int64        `json:"backpackLevel"`
	XPBoostUntil  *time.Time   `json:"xpBoostUntil" doc:"Null when no boost runs"`
	DungeonsLeft  int          `json:"dungeonsLeft"`
	MaxDungeons   int          `json:"maxDungeons"`
	Today         rewardsToday `json:"today"`
	Suspended     bool         `json:"suspended"`
	// SuspendedUntil is null for a suspension without an end.
	SuspendedUntil *time.Time `json:"suspendedUntil"`
	Listings       []saleItem `json:"listings"`
	Auctions       []saleItem `json:"auctions"`
}

func (h *Handler) account(ctx context.Context, in *Target) (*api.Output[accountView], error) {
	acc, err := h.admin.Account(ctx, in.PlayerID)
	if err != nil {
		return nil, failure(err)
	}

	now := time.Now()
	view := accountView{
		BackpackLevel: acc.Player.BackpackLevel,
		DungeonsLeft:  acc.Limits.DungeonsLeft,
		MaxDungeons:   models.MaxDungeons,
		Today: rewardsToday{
			Duels:  acc.Limits.DuelsRewardedToday,
			Grimm:  acc.Limits.GrimmRewardedToday,
			Arenas: acc.Limits.ArenasRewardedToday,
			Chat:   acc.Limits.ChatXPRewardedToday,
			Drops:  acc.Limits.BoxDropsToday,
		},
		Suspended: acc.Player.Suspended(now),
		Listings:  make([]saleItem, len(acc.Listings)),
		Auctions:  make([]saleItem, len(acc.Auctions)),
	}
	if acc.Player.XPBoostActive(now) {
		view.XPBoostUntil = acc.Player.XPBoostUntil
	}
	if view.Suspended && acc.Player.SuspendedUntil.Before(models.SuspendedForGood) {
		view.SuspendedUntil = acc.Player.SuspendedUntil
	}
	for i, l := range acc.Listings {
		view.Listings[i] = newSale(l.ID, l.Card, l.Price, nil)
	}
	for i, a := range acc.Auctions {
		view.Auctions[i] = newSale(a.ID, a.Card, a.GetPrice(), &a.EndsAt)
	}
	return api.OK(view), nil
}

// plainInput is an action that needs nothing but its player.
type plainInput struct {
	Target
	Body struct{ Why }
}

func (h *Handler) resetLimits(ctx context.Context, in *plainInput) (*api.Output[done], error) {
	return answer(h.admin.ResetLimits(ctx, action(ctx, in.Target, in.Body.Why)))
}

func (h *Handler) refillDungeons(ctx context.Context, in *plainInput) (*api.Output[done], error) {
	return answer(h.admin.RefillDungeons(ctx, action(ctx, in.Target, in.Body.Why)))
}

func (h *Handler) unsuspend(ctx context.Context, in *plainInput) (*api.Output[done], error) {
	return answer(h.admin.Unsuspend(ctx, action(ctx, in.Target, in.Body.Why)))
}

type backpackInput struct {
	Target
	Body struct {
		Why
		Level int64 `json:"level" doc:"The new backpack level"`
	}
}

func (h *Handler) setBackpack(ctx context.Context, in *backpackInput) (*api.Output[done], error) {
	return answer(h.admin.SetBackpack(ctx, action(ctx, in.Target, in.Body.Why), in.Body.Level))
}

type boostInput struct {
	Target
	Body struct {
		Why
		Hours int64 `json:"hours" doc:"Hours to add; 0 ends the running boost"`
	}
}

func (h *Handler) giveBoost(ctx context.Context, in *boostInput) (*api.Output[done], error) {
	return answer(h.admin.GiveBoost(ctx, action(ctx, in.Target, in.Body.Why), in.Body.Hours))
}

type suspendInput struct {
	Target
	Body struct {
		Why
		Days int `json:"days" doc:"How long; 0 is for good"`
	}
}

func (h *Handler) suspend(ctx context.Context, in *suspendInput) (*api.Output[done], error) {
	return answer(h.admin.Suspend(ctx, action(ctx, in.Target, in.Body.Why), in.Body.Days))
}

type saleInput struct {
	Target
	SaleID string `path:"saleId" format:"uuid" doc:"The listing's or auction's id"`
	Body   struct{ Why }
}

func (h *Handler) cancelListing(ctx context.Context, in *saleInput) (*api.Output[done], error) {
	id, err := uuid.Parse(in.SaleID)
	if err != nil {
		return nil, api.BadRequest("This is not a listing id.")
	}
	return answer(h.admin.CancelListing(ctx, action(ctx, in.Target, in.Body.Why), id))
}

func (h *Handler) cancelAuction(ctx context.Context, in *saleInput) (*api.Output[done], error) {
	id, err := uuid.Parse(in.SaleID)
	if err != nil {
		return nil, api.BadRequest("This is not an auction id.")
	}
	return answer(h.admin.CancelAuction(ctx, action(ctx, in.Target, in.Body.Why), id))
}

type recipientsInput struct {
	ActiveDays int `query:"activeDays" minimum:"0" doc:"Only who played in the last days; 0 is everyone"`
}

// recipients says how many players a gift would reach, and hands out the id
// to send it with, which makes sending it twice harmless.
type recipients struct {
	ID      string `json:"id"`
	Players int    `json:"players"`
}

func (h *Handler) recipients(ctx context.Context, in *recipientsInput) (*api.Output[recipients], error) {
	ids, err := h.admin.Recipients(ctx, time.Now(), in.ActiveDays)
	if err != nil {
		return nil, failure(err)
	}
	return api.OK(recipients{ID: uuid.New().String(), Players: len(ids)}), nil
}

type everyoneInput struct {
	Body struct {
		Why
		ID         string `json:"id" format:"uuid" doc:"The id GET /everyone gave"`
		ActiveDays int    `json:"activeDays,omitempty" doc:"Only who played in the last days; 0 is everyone"`
		What       string `json:"what" doc:"liens, dust or boxes"`
		Amount     int64  `json:"amount" doc:"How much each player gets"`
		Type       string `json:"type,omitempty" doc:"The boxes' type"`
		Card       string `json:"card,omitempty" doc:"The card special boxes yield"`
		Set        string `json:"set,omitempty" doc:"The set special boxes roll from"`
	}
}

func (h *Handler) giveEveryone(ctx context.Context, in *everyoneInput) (*api.Output[done], error) {
	b := in.Body
	id, err := uuid.Parse(b.ID)
	if err != nil {
		return nil, api.BadRequest("Reload the page and try again.")
	}
	return answer(h.admin.GiveEveryone(ctx, websession.GetSessionFromContext(ctx).PlayerID, b.Reason, admin.Gift{
		ID: id, ActiveDays: b.ActiveDays, What: b.What, Amount: b.Amount,
		Box: models.LootBoxType(b.Type), CardID: b.Card, SetID: b.Set,
	}))
}

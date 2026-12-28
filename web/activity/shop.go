package activity

import (
	"context"
	"log/slog"
	"net/http"
	"sort"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/disgoorg/snowflake/v2"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/shop"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// registerShop adds the shop endpoints: the price list with the wallet, and
// buying, with the same rules and refusals as /shop.
func (h *Handler) registerShop(g huma.API, requireAuth func(*huma.Operation)) {
	huma.Get(g, "/shop", h.getShop, requireAuth)
	huma.Post(g, "/shop/buy", h.buy, requireAuth)
}

type activityShopItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Price is for one amount: one hour, one pack, one box, one exchange.
	Price int64 `json:"price"`
	// Currency is liens, dust or none.
	Currency string `json:"currency"`
}

type activityCardType struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type activityShop struct {
	Liens int64 `json:"liens"`
	Dust  int64 `json:"dust"`
	// BoostUntil is when the running XP boost ends, in unix seconds; null
	// without one.
	BoostUntil *int64             `json:"boostUntil"`
	Boxes      int                `json:"boxes"`
	BoxSlots   int64              `json:"boxSlots"`
	MaxAmount  int                `json:"maxAmount"`
	Items      []activityShopItem `json:"items"`
	// Cards is what a special box may be bought for, by name.
	Cards []activityCardType `json:"cards"`
}

type shopOutput struct {
	Body activityShop
}

func currencyName(c shop.Currency) string {
	switch c {
	case shop.CurrencyLiens:
		return "liens"
	case shop.CurrencyDust:
		return "dust"
	}
	return "none"
}

// shopCardTypes is every card a special box can be for, sorted by name. A
// card that is not out yet is left out.
func shopCardTypes() []activityCardType {
	out := make([]activityCardType, 0, len(cards.Cards))
	for id, c := range cards.Cards {
		if !c.IsLootable() {
			continue
		}
		out = append(out, activityCardType{ID: id, Name: c.Name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (h *Handler) shopState(ctx context.Context, playerID string) (*activityShop, error) {
	id, err := snowflake.Parse(playerID)
	if err != nil {
		return nil, api.InternalError("could not load the shop")
	}
	p, err := h.deps.DB.LoadPlayer(ctx, id, models.WithLootBoxes)
	if err != nil {
		slog.Error("activity shop: could not load the player", "err", err)
		return nil, api.InternalError("could not load the shop")
	}

	out := &activityShop{
		Liens:     p.Liens,
		Dust:      p.Dust,
		Boxes:     len(p.Lootboxes),
		BoxSlots:  p.BackpackLevel,
		MaxAmount: shop.MaxAmount,
		Items:     make([]activityShopItem, 0, len(shop.Items)),
		Cards:     shopCardTypes(),
	}
	if p.XPBoostActive(time.Now()) {
		end := p.XPBoostUntil.Unix()
		out.BoostUntil = &end
	}
	for _, item := range shop.Items {
		price, err := shop.Price(item, 1, p.BackpackLevel)
		if err != nil {
			continue
		}
		out.Items = append(out.Items, activityShopItem{
			ID:       string(item),
			Name:     shop.Name(item),
			Price:    price,
			Currency: currencyName(shop.CurrencyOf(item)),
		})
	}
	return out, nil
}

func (h *Handler) getShop(ctx context.Context, _ *struct{}) (*shopOutput, error) {
	state, err := h.shopState(ctx, websession.GetSessionFromContext(ctx).PlayerID)
	if err != nil {
		return nil, err
	}
	return &shopOutput{Body: *state}, nil
}

type buyInput struct {
	Body struct {
		Item   string `json:"item" maxLength:"32"`
		Amount int64  `json:"amount,omitempty"`
		// Card is the card type a special box is for; empty for any.
		Card string `json:"card,omitempty" maxLength:"64"`
	}
}

type buyOutput struct {
	Body struct {
		Message string       `json:"message"`
		Shop    activityShop `json:"shop"`
	}
}

// refused is a purchase or a start the rules turned down: the page shows
// the sentence as it is.
func refused(message string) error {
	return api.NewStatusError(http.StatusConflict, api.ErrorCode("refused"), message)
}

// buy runs one purchase, and answers what it did and the shop after it.
func (h *Handler) buy(ctx context.Context, in *buyInput) (*buyOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID

	item := shop.Item(in.Body.Item)
	amount, msg := shop.CheckOrder(item, in.Body.Amount, in.Body.Card)
	if msg != "" {
		return nil, refused(msg)
	}

	receipt, err := shop.Purchase(ctx, h.deps.DB, playerID, item, amount, in.Body.Card)
	if msg, ok := shop.Refusal(err); ok {
		return nil, refused(msg)
	}
	if err != nil {
		slog.Error("activity shop: the purchase failed", "err", err, "item", item)
		return nil, api.InternalError("the purchase failed")
	}

	state, err := h.shopState(ctx, playerID)
	if err != nil {
		return nil, err
	}
	out := &buyOutput{}
	out.Body.Message = receipt.Plain()
	out.Body.Shop = *state
	return out, nil
}

package admin

import (
	"context"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/admin"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/web/api"
)

// CardValues are the values a card's stats come from.
type CardValues struct {
	Level  int64   `json:"level" query:"level" doc:"1 to 500"`
	Rarity int     `json:"rarity" query:"rarity" doc:"0 (common) to 5 (collector)"`
	IV     float64 `json:"iv" query:"iv" doc:"0 to 100"`
	EV     float64 `json:"ev" query:"ev" doc:"0 to 15"`
	Buffs  int     `json:"buffs" query:"buffs" doc:"0 to 3"`
}

func (v CardValues) stats() admin.CardStats {
	return admin.CardStats{Level: v.Level, Rarity: v.Rarity, IV: v.IV, EV: v.EV, Buffs: v.Buffs}
}

type cardStatsInput struct {
	Type string `query:"type" doc:"The card type id"`
	CardValues
}

// cardStats is what a card fights with.
type cardStats struct {
	Health  int `json:"health"`
	Aura    int `json:"aura"`
	Armor   int `json:"armor"`
	Damage  int `json:"damage"`
	Healing int `json:"healing"`
	Speed   int `json:"speed"`
}

// cardStats previews a card's stats, so the panel never copies the formula.
func (h *Handler) cardStats(_ context.Context, in *cardStatsInput) (*api.Output[cardStats], error) {
	s, err := admin.PreviewStats(in.Type, in.stats())
	if err != nil {
		return nil, failure(err)
	}
	return api.OK(cardStats(s)), nil
}

// cardItem is one card of a player, as the card editor starts from it.
type cardItem struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	Grimm       bool   `json:"grimm"`
	XP          int64  `json:"xp"`
	XPThreshold int64  `json:"xpThreshold"`
	// Available is false while the card is listed, auctioned or away.
	Available bool `json:"available"`
	CardValues
}

func (h *Handler) cards(ctx context.Context, in *Target) (*api.Output[[]cardItem], error) {
	owned, err := h.admin.PlayerCards(ctx, in.PlayerID)
	if err != nil {
		return nil, failure(err)
	}
	items := make([]cardItem, len(owned))
	for i, c := range owned {
		items[i] = cardItem{
			ID: c.ID.String(), Type: c.CardType, Name: c.CardType, Grimm: c.IsGrimm(),
			XP: c.ExperiencePoints, XPThreshold: c.ExperiencePointsThreshold, Available: c.Available,
			CardValues: CardValues{Level: c.Level, Rarity: c.Rarity, IV: c.IndividualValue, EV: c.EV(), Buffs: c.Buffs},
		}
		if def := cards.Cards[c.CardType]; def != nil {
			items[i].Name = def.Name
		}
	}
	return api.OK(items), nil
}

type giveCardInput struct {
	Target
	Body struct {
		Why
		Notice
		CardValues
		Type string `json:"type" doc:"The card type id"`
	}
}

func (h *Handler) giveCard(ctx context.Context, in *giveCardInput) (*api.Output[done], error) {
	return answer(h.admin.GiveCard(ctx, gift(ctx, in.Target, in.Body.Why, in.Body.Notice), in.Body.Type, in.Body.stats()))
}

type CardTarget struct {
	Target
	CardID string `path:"cardId" format:"uuid" doc:"The card's id"`
}

type editCardInput struct {
	CardTarget
	Body struct {
		Why
		Level  *int64   `json:"level,omitempty" doc:"A new level restarts at 0 XP"`
		XP     *int64   `json:"xp,omitempty"`
		Rarity *int     `json:"rarity,omitempty"`
		IV     *float64 `json:"iv,omitempty"`
		EV     *float64 `json:"ev,omitempty"`
		Buffs  *int     `json:"buffs,omitempty"`
	}
}

func (h *Handler) editCard(ctx context.Context, in *editCardInput) (*api.Output[done], error) {
	id, err := uuid.Parse(in.CardID)
	if err != nil {
		return nil, api.BadRequest("This is not a card id.")
	}
	b := in.Body
	return answer(h.admin.EditCard(ctx, action(ctx, in.Target, b.Why), id, admin.CardEdit{
		Level: b.Level, XP: b.XP, Rarity: b.Rarity, IV: b.IV, EV: b.EV, Buffs: b.Buffs,
	}))
}

type removeCardInput struct {
	CardTarget
	Body struct{ Why }
}

func (h *Handler) removeCard(ctx context.Context, in *removeCardInput) (*api.Output[done], error) {
	id, err := uuid.Parse(in.CardID)
	if err != nil {
		return nil, api.BadRequest("This is not a card id.")
	}
	return answer(h.admin.RemoveCard(ctx, action(ctx, in.Target, in.Body.Why), id))
}

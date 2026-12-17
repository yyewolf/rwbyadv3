package activity

import (
	"context"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// registerCards adds the collection endpoints: the backpack, choosing the
// selected card and the favourites.
func (h *Handler) registerCards(g huma.API, requireAuth func(*huma.Operation)) {
	huma.Get(g, "/cards", h.getCards, requireAuth)
	huma.Put(g, "/cards/selected", h.selectCard, requireAuth)
	huma.Put(g, "/cards/favorite", h.favoriteCard, requireAuth)
}

type activityStats struct {
	Health  int `json:"health"`
	Aura    int `json:"aura"`
	Armor   int `json:"armor"`
	Damage  int `json:"damage"`
	Healing int `json:"healing"`
	Speed   int `json:"speed"`
}

// activityCard is one card of the backpack. Number is the card's place in
// the backpack, the number /info and /select answer to.
type activityCard struct {
	ID         string        `json:"id"`
	Number     int           `json:"number"`
	CardType   string        `json:"cardType"`
	Name       string        `json:"name"`
	Rarity     int           `json:"rarity"`
	Level      int64         `json:"level"`
	XP         int64         `json:"xp"`
	XPNext     int64         `json:"xpNext"`
	IV         float64       `json:"iv"`
	EV         int           `json:"ev"`
	Buffs      int           `json:"buffs"`
	Grimm      bool          `json:"grimm"`
	Favorite   bool          `json:"favorite"`
	Categories []string      `json:"categories"`
	Stats      activityStats `json:"stats"`
}

type activityCollection struct {
	// SelectedID is the selected card's id, "" when none is.
	SelectedID string         `json:"selectedId"`
	Cards      []activityCard `json:"cards"`
}

type collectionOutput struct {
	Body activityCollection
}

// cardView maps a card, loaded with its type, to the wire shape.
func cardView(c *models.Card, number int, favorite bool) activityCard {
	out := activityCard{
		ID:         c.ID.String(),
		Number:     number,
		CardType:   c.CardType,
		Name:       c.CardType,
		Rarity:     c.Rarity,
		Level:      c.Level,
		XP:         c.ExperiencePoints,
		XPNext:     c.ExperiencePointsThreshold,
		IV:         c.IndividualValue,
		EV:         c.EffortValue,
		Buffs:      c.Buffs,
		Grimm:      c.IsGrimm(),
		Favorite:   favorite,
		Categories: []string{},
	}
	if def := c.Primitive(); def != nil {
		out.Name = def.Name
		if def.Categories != nil {
			out.Categories = def.Categories
		}
		s := c.ComputedStats()
		out.Stats = activityStats{Health: s.Health, Aura: s.Aura, Armor: s.Armor, Damage: s.Damage, Healing: s.Healing, Speed: s.Speed}
	} else if c.Type != nil {
		out.Name = c.Type.Name
	}
	return out
}

// getCards answers the player's backpack: the available cards in backpack
// order, as /inventory lists them, with the selected card's id.
func (h *Handler) getCards(ctx context.Context, _ *struct{}) (*collectionOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID
	collection, err := h.collection(ctx, playerID)
	if err != nil {
		return nil, err
	}
	return &collectionOutput{Body: *collection}, nil
}

func (h *Handler) collection(ctx context.Context, playerID string) (*activityCollection, error) {
	player, err := h.deps.DB.Players.Where(ant.Eq(&models.Players.ID, playerID)).Single(ctx)
	if err != nil {
		slog.Error("activity cards: could not load the player", "err", err)
		return nil, api.InternalError("could not load your cards")
	}
	favorites, err := h.deps.DB.PlayerFavoriteCardIDs(ctx, playerID)
	if err != nil {
		slog.Error("activity cards: could not load the favourites", "err", err)
		return nil, api.InternalError("could not load your cards")
	}
	available, err := models.WithCardDetails(h.deps.DB.PlayerCards(playerID)).
		Where(ant.Eq(&models.Cards.Available, true)).
		All(ctx)
	if err != nil {
		slog.Error("activity cards: could not load the cards", "err", err)
		return nil, api.InternalError("could not load your cards")
	}

	out := &activityCollection{Cards: make([]activityCard, 0, len(available))}
	if player.SelectedCardID != nil {
		out.SelectedID = player.SelectedCardID.String()
	}
	for i, c := range available {
		out.Cards = append(out.Cards, cardView(c, i+1, favorites[c.ID]))
	}
	return out, nil
}

type cardInput struct {
	Body struct {
		Card string `json:"card" maxLength:"64"`
	}
}

type selectOutput struct {
	Body activityCollection
}

// ownedCard is the player's available card with that id, or the refusal to
// answer.
func (h *Handler) ownedCard(ctx context.Context, playerID, id string) (*models.Card, error) {
	cardID, err := uuid.Parse(id)
	if err != nil {
		return nil, badRequest("that is not a card id")
	}
	card, err := models.WithCardDetails(h.deps.DB.Cards.Where(
		ant.Eq(&models.Cards.ID, cardID),
		ant.Eq(&models.Cards.PlayerID, playerID),
		ant.Eq(&models.Cards.Available, true),
	)).Single(ctx)
	if models.IsNotFound(err) {
		return nil, api.NewStatusError(http.StatusNotFound, api.ErrorCode("card_gone"),
			"You do not have this card available anymore.")
	}
	if err != nil {
		slog.Error("activity cards: could not load the card", "err", err)
		return nil, api.InternalError("could not load the card")
	}
	return card, nil
}

// selectCard makes a card the player's selected one, like /select, and
// answers the collection again.
func (h *Handler) selectCard(ctx context.Context, in *cardInput) (*selectOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID
	card, err := h.ownedCard(ctx, playerID, in.Body.Card)
	if err != nil {
		return nil, err
	}
	if err := h.deps.DB.UpdatePlayer(ctx, playerID, ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
		slog.Error("activity cards: could not select the card", "err", err)
		return nil, api.InternalError("could not select the card")
	}
	collection, err := h.collection(ctx, playerID)
	if err != nil {
		return nil, err
	}
	return &selectOutput{Body: *collection}, nil
}

type favoriteInput struct {
	Body struct {
		Card     string `json:"card" maxLength:"64"`
		Favorite bool   `json:"favorite"`
	}
}

type favoriteOutput struct {
	Body struct {
		Favorite bool `json:"favorite"`
	}
}

// favoriteCard adds a card to the favourites or takes it out, like
// /favorite. Asking for the state the card is already in is not an error.
func (h *Handler) favoriteCard(ctx context.Context, in *favoriteInput) (*favoriteOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID
	card, err := h.ownedCard(ctx, playerID, in.Body.Card)
	if err != nil {
		return nil, err
	}

	if in.Body.Favorite {
		_, err = h.deps.DB.CardFavorites.Upsert(ctx,
			&models.CardFavorite{PlayerID: playerID, CardID: card.ID},
			ant.OnConflict(&models.CardFavorites.PlayerID).And(ant.F(&models.CardFavorites.CardID)).DoNothing())
	} else {
		_, err = h.deps.DB.CardFavorites.Where(
			ant.Eq(&models.CardFavorites.PlayerID, playerID),
			ant.Eq(&models.CardFavorites.CardID, card.ID),
		).Delete(ctx)
	}
	if err != nil {
		slog.Error("activity cards: could not change the favourite", "err", err)
		return nil, api.InternalError("could not change the favourite")
	}

	out := &favoriteOutput{}
	out.Body.Favorite = in.Body.Favorite
	return out, nil
}

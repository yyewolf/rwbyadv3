package activity

import (
	"context"
	"log/slog"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/commands/missions"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// registerMissions adds the expedition endpoints: what is out, and sending
// a card away, with the same rules and refusals as /mission and /hunt.
func (h *Handler) registerMissions(g huma.API, requireAuth func(*huma.Operation)) {
	huma.Get(g, "/missions", h.getMissions, requireAuth)
	huma.Post(g, "/missions", h.startMission, requireAuth)
}

// activityExpedition is a card out on a mission or a hunt.
type activityExpedition struct {
	Kind  string       `json:"kind"`
	Title string       `json:"title"`
	Card  activityCard `json:"card"`
	// EndsAt is when the card comes back, in unix seconds.
	EndsAt int64 `json:"endsAt"`
}

// activityExpeditionKind is one kind of expedition a card can go on.
type activityExpeditionKind struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// Takes is the cards it sends: characters or grimm.
	Takes string `json:"takes"`
	// Seconds is how long it runs.
	Seconds int64 `json:"seconds"`
	// Busy says one of this kind is already out: one at a time.
	Busy bool `json:"busy"`
}

type activityMissions struct {
	Expeditions []activityExpedition     `json:"expeditions"`
	Kinds       []activityExpeditionKind `json:"kinds"`
}

type missionsOutput struct {
	Body activityMissions
}

var expeditionKinds = []models.ExpeditionKind{models.ExpeditionMission, models.ExpeditionHunt}

func kindTitle(kind models.ExpeditionKind) string {
	s := string(kind)
	return strings.ToUpper(s[:1]) + s[1:]
}

func (h *Handler) missionsState(ctx context.Context, playerID string) (*activityMissions, error) {
	rows, err := h.deps.DB.Expeditions.
		Where(
			ant.Eq(&models.Expeditions.PlayerID, playerID),
			ant.Eq(&models.Expeditions.Status, models.ExpeditionActive),
		).
		IncludeOne(&models.Expeditions.Card, models.WithCardDetails).
		All(ctx)
	if err != nil {
		slog.Error("activity missions: could not load the expeditions", "err", err)
		return nil, api.InternalError("could not load your missions")
	}

	out := &activityMissions{Expeditions: make([]activityExpedition, 0, len(rows))}
	busy := map[models.ExpeditionKind]bool{}
	for _, e := range rows {
		busy[e.Kind] = true
		title := kindTitle(e.Kind)
		if f, ok := missions.FlavorByID(e.Kind, e.Flavor); ok {
			title = f.Title
		}
		x := activityExpedition{Kind: string(e.Kind), Title: title, EndsAt: e.EndsAt.Unix()}
		if e.Card != nil {
			x.Card = cardView(e.Card, 0, false)
		}
		out.Expeditions = append(out.Expeditions, x)
	}
	for _, kind := range expeditionKinds {
		takes := "characters"
		if kind == models.ExpeditionHunt {
			takes = "grimm"
		}
		out.Kinds = append(out.Kinds, activityExpeditionKind{
			Kind:    string(kind),
			Label:   kindTitle(kind),
			Takes:   takes,
			Seconds: int64(missions.Durations[kind].Seconds()),
			Busy:    busy[kind],
		})
	}
	return out, nil
}

func (h *Handler) getMissions(ctx context.Context, _ *struct{}) (*missionsOutput, error) {
	state, err := h.missionsState(ctx, websession.GetSessionFromContext(ctx).PlayerID)
	if err != nil {
		return nil, err
	}
	return &missionsOutput{Body: *state}, nil
}

type startMissionInput struct {
	Body struct {
		Kind string `json:"kind" enum:"mission,hunt"`
		Card string `json:"card" maxLength:"64"`
	}
}

type startMissionOutput struct {
	Body struct {
		Message  string           `json:"message"`
		Missions activityMissions `json:"missions"`
	}
}

// startMission sends a card away, and answers the story it left on and
// the expeditions after it.
func (h *Handler) startMission(ctx context.Context, in *startMissionInput) (*startMissionOutput, error) {
	playerID := websession.GetSessionFromContext(ctx).PlayerID
	kind := models.ExpeditionKind(in.Body.Kind)

	player, err := h.deps.DB.Players.Where(ant.Eq(&models.Players.ID, playerID)).Single(ctx)
	if err != nil {
		slog.Error("activity missions: could not load the player", "err", err)
		return nil, api.InternalError("could not start the mission")
	}
	card, err := h.ownedCard(ctx, playerID, in.Body.Card)
	if err != nil {
		return nil, err
	}

	_, flavor, err := missions.Start(ctx, h.deps, player, card, kind)
	if msg, ok := missions.StartRefusal(err, kind); ok {
		return nil, refused(msg)
	}
	if err != nil {
		slog.Error("activity missions: could not start the expedition", "err", err)
		return nil, api.InternalError("could not start the mission")
	}

	state, err := h.missionsState(ctx, playerID)
	if err != nil {
		return nil, err
	}
	out := &startMissionOutput{}
	out.Body.Message = cardView(card, 0, false).Name + " left on " + flavor.Title + "."
	out.Body.Missions = *state
	return out, nil
}

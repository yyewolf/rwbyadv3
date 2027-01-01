package admin

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/hunts"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/releases"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/hunt"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// heldTeam is a team the next hunt can put in its vote.
type heldTeam struct {
	Name  string   `json:"name"`
	Cards []string `json:"cards"`
}

// huntItem is one hunt as the panel lists it.
type huntItem struct {
	ID          string    `json:"id"`
	HomeGuildID string    `json:"homeGuildId"`
	StartsAt    time.Time `json:"startsAt"`
	VoteEndsAt  time.Time `json:"voteEndsAt"`
	HuntEndsAt  time.Time `json:"huntEndsAt"`
	Goals       []int     `json:"goals"`
	Reached     int       `json:"reached"`
	hunt.View
}

type huntsPage struct {
	Hunts []huntItem `json:"hunts"`
	Teams []heldTeam `json:"teams"`
	// Servers is how many servers hear of a hunt.
	Servers int64 `json:"servers"`
}

func (h *Handler) listHunts(ctx context.Context, _ *struct{}) (*api.Output[huntsPage], error) {
	page := huntsPage{Hunts: []huntItem{}, Teams: []heldTeam{}}
	rows, err := h.hunts.DB.Hunts.OrderByDesc(&models.Hunts.CreatedAt).Limit(20).All(ctx)
	if err != nil {
		return nil, failure(err)
	}
	for _, row := range rows {
		state, err := hunts.StateOf(ctx, h.hunts.DB, row)
		if err != nil {
			return nil, failure(err)
		}
		page.Hunts = append(page.Hunts, huntItem{
			ID: row.ID.String(), HomeGuildID: row.HomeGuildID,
			StartsAt: row.StartsAt, VoteEndsAt: row.VoteEndsAt, HuntEndsAt: row.EndsAt,
			Goals: row.Goals.V, Reached: row.Reached, View: *hunt.ViewOf(state),
		})
	}
	for _, name := range releases.Held(cards.Cards) {
		team := heldTeam{Name: name}
		for _, c := range releases.Members(cards.Cards, name) {
			team.Cards = append(team.Cards, c.Name)
		}
		page.Teams = append(page.Teams, team)
	}
	page.Servers, err = h.hunts.DB.GuildSettings.Where(
		ant.Eq(&models.GuildSettings.HuntAnnouncements, true),
		ant.IsNotNull(&models.GuildSettings.NotificationChannelID),
	).Count(ctx)
	if err != nil {
		return nil, failure(err)
	}
	return api.OK(page), nil
}

type huntInput struct {
	Body struct {
		Name        string    `json:"name"`
		HomeGuildID string    `json:"homeGuildId" doc:"The server that gets a boss every day"`
		Teams       []string  `json:"teams"`
		Goals       []int     `json:"goals" doc:"Arenas won for each release, rising"`
		StartsAt    time.Time `json:"startsAt,omitempty" doc:"Now when empty"`
		VoteHours   int       `json:"voteHours"`
		HuntHours   int       `json:"huntHours"`
	}
}

func (h *Handler) createHunt(ctx context.Context, in *huntInput) (*api.Output[done], error) {
	_, err := h.hunts.Create(ctx, adminID(ctx), hunts.Plan{
		Name: in.Body.Name, HomeGuildID: in.Body.HomeGuildID, Teams: in.Body.Teams, Goals: in.Body.Goals,
		StartsAt: in.Body.StartsAt,
		Vote:     time.Duration(in.Body.VoteHours) * time.Hour,
		Hunt:     time.Duration(in.Body.HuntHours) * time.Hour,
	})
	return huntAnswer("The hunt is planned. It runs by itself from here.", err)
}

// HuntTarget is the hunt an action is about.
type HuntTarget struct {
	HuntID uuid.UUID `path:"huntId"`
}

type huntGoalsInput struct {
	HuntTarget
	Body struct {
		Goals []int `json:"goals"`
	}
}

func (h *Handler) setHuntGoals(ctx context.Context, in *huntGoalsInput) (*api.Output[done], error) {
	return huntAnswer("The goals are changed.", h.hunts.SetGoals(ctx, adminID(ctx), in.HuntID, in.Body.Goals))
}

func (h *Handler) skipHuntPhase(ctx context.Context, in *HuntTarget) (*api.Output[done], error) {
	return huntAnswer("The phase is over. The next one opens within a minute.", h.hunts.Skip(ctx, adminID(ctx), in.HuntID))
}

func (h *Handler) cancelHunt(ctx context.Context, in *HuntTarget) (*api.Output[done], error) {
	return huntAnswer("The hunt is cancelled.", h.hunts.Cancel(ctx, adminID(ctx), in.HuntID))
}

func adminID(ctx context.Context) string { return websession.GetSessionFromContext(ctx).PlayerID }

func huntAnswer(message string, err error) (*api.Output[done], error) {
	var refused hunts.Refused
	if errors.As(err, &refused) {
		return nil, api.BadRequest(refused.Error())
	}
	return answer(message, err)
}

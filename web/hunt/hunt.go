// Package hunt serves the public state of the community hunt on
// GET /apis/hunt, for the homepage and the Activity's Home.
package hunt

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/hunts"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
)

// keep is how long one read serves every visitor.
const keep = 15 * time.Second

// Team is one team of the vote, or one goal of the hunt.
type Team struct {
	Name string `json:"name"`
	// Share is the percent of voters who picked it.
	Share int `json:"share"`
	// Goal is the wins that release it, 0 when the vote did not pick it.
	Goal     int  `json:"goal"`
	Released bool `json:"released"`
}

// View is a hunt as everybody may see it.
type View struct {
	Name   string `json:"name"`
	Status string `json:"status" doc:"voting, hunting or finished"`
	// EndsAt is when the current phase ends.
	EndsAt time.Time `json:"endsAt"`
	Picks  int       `json:"picks" doc:"How many teams the vote picks"`
	Voters int       `json:"voters"`
	Wins   int       `json:"wins"`
	// Teams is the ballot while voting, the goals in order after.
	Teams []Team `json:"teams"`
}

// ViewOf is the public side of a hunt's state.
func ViewOf(s *hunts.State) *View {
	h := s.Hunt
	v := &View{
		Name: h.Name, Status: string(h.Status), EndsAt: h.EndsAt,
		Picks: len(h.Goals.V), Voters: s.Voters, Wins: s.Wins, Teams: []Team{},
	}
	if h.Status == models.HuntScheduled || h.Status == models.HuntVoting {
		v.EndsAt = h.VoteEndsAt
		for _, name := range h.Teams.V {
			v.Teams = append(v.Teams, Team{Name: name, Share: s.Share(name)})
		}
		return v
	}
	for i, name := range h.Ranking.V {
		v.Teams = append(v.Teams, Team{Name: name, Share: s.Share(name), Goal: h.Goals.V[i], Released: i < h.Reached})
	}
	return v
}

type handler struct {
	db *models.DB

	mu   sync.Mutex
	at   time.Time
	last *View
}

// NewHandler registers the operation.
func NewHandler(deps *deps.Deps, humaAPI huma.API) {
	h := &handler{db: deps.DB}
	huma.Get(humaAPI, "/apis/hunt", h.get)
}

// get answers the hunt to show, null when there is none.
func (h *handler) get(ctx context.Context, _ *struct{}) (*api.Output[*View], error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if time.Since(h.at) < keep {
		return api.OK(h.last), nil
	}
	// Not the visitor's context: the answer is for the next ones too.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	state, err := hunts.Current(ctx, h.db)
	if err != nil {
		slog.Error("could not read the community hunt", "err", err)
		return nil, api.InternalError("Could not load the hunt.")
	}
	h.last, h.at = nil, time.Now()
	if state != nil {
		h.last = ViewOf(state)
	}
	return api.OK(h.last), nil
}

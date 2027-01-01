// Package hunts runs the community hunts: players of every server vote for
// the held back teams they want, then the arenas they win together release
// them one by one. An admin creates a hunt; a job that ticks every minute
// takes it from there: it opens and closes the vote, counts the wins,
// releases the teams, pays the fighters, sends bosses out and announces each
// step.
package hunts

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/releases"
)

// What a hunt may be.
const (
	MaxName  = 60
	MaxTeams = 25 // what a Discord menu holds
	MaxGoals = 10
	MinPhase = time.Hour
	MaxPhase = 30 * 24 * time.Hour
)

// shownAfter is how long a finished hunt's result stays up.
const shownAfter = 48 * time.Hour

// Refused is a hunt or a vote that cannot be: nothing was written, and the
// message says why.
type Refused string

func (r Refused) Error() string { return string(r) }

// Service creates hunts, takes votes and reads where a hunt stands.
type Service struct {
	DB   *models.DB
	Jobs *jobs.Client
}

// Plan is a hunt an admin asks for.
type Plan struct {
	Name        string
	HomeGuildID string
	Teams       []string
	Goals       []int
	StartsAt    time.Time // now when zero
	Vote, Hunt  time.Duration
}

func (p Plan) check(held []string, now time.Time) error {
	switch {
	case p.Name == "" || utf8.RuneCountInString(p.Name) > MaxName:
		return Refused(fmt.Sprintf("Give the hunt a name of at most %d characters.", MaxName))
	case p.Vote < MinPhase || p.Vote > MaxPhase || p.Hunt < MinPhase || p.Hunt > MaxPhase:
		return Refused("The vote and the hunt last from 1 hour to 30 days each.")
	case p.StartsAt.Before(now.Add(-time.Minute)):
		return Refused("The start is in the past.")
	case len(p.Teams) < len(p.Goals) || len(p.Teams) > MaxTeams:
		return Refused(fmt.Sprintf("Put at least as many teams as goals in the vote, and at most %d.", MaxTeams))
	}
	for i, team := range p.Teams {
		if !slices.Contains(held, team) {
			return Refused(team + " is not a held back team.")
		}
		if slices.Contains(p.Teams[:i], team) {
			return Refused(team + " is in the vote twice.")
		}
	}
	return checkGoals(p.Goals)
}

func checkGoals(goals []int) error {
	if len(goals) == 0 || len(goals) > MaxGoals {
		return Refused(fmt.Sprintf("Set 1 to %d goals.", MaxGoals))
	}
	last := 0
	for _, g := range goals {
		if g <= last {
			return Refused("Each goal must take more wins than the one before.")
		}
		last = g
	}
	return nil
}

// open are the statuses of a hunt that is not over.
var open = []models.HuntStatus{models.HuntScheduled, models.HuntVoting, models.HuntRunning}

// Create plans a hunt. Only one may be open at a time: arenas would count
// for both.
func (s *Service) Create(ctx context.Context, adminID string, p Plan) (*models.Hunt, error) {
	now := time.Now()
	if p.StartsAt.IsZero() {
		p.StartsAt = now
	}
	p.Name = strings.TrimSpace(p.Name)
	if err := p.check(releases.Held(cards.Cards), now); err != nil {
		return nil, err
	}

	home, err := s.DB.GuildSettingFor(ctx, p.HomeGuildID)
	if err != nil {
		return nil, err
	}
	if home.NotificationChannelID == nil || *home.NotificationChannelID == "" {
		return nil, Refused("The home server has no announcement channel: run /config channel there first.")
	}
	if !home.ArenasEnabled || !home.HuntAnnouncements {
		return nil, Refused("The home server turned arenas or community hunts off in /config.")
	}

	h := &models.Hunt{
		Name:        p.Name,
		Status:      models.HuntScheduled,
		HomeGuildID: p.HomeGuildID,
		Teams:       ant.JSON[[]string]{V: p.Teams},
		Goals:       ant.JSON[[]int]{V: p.Goals},
		Ranking:     ant.JSON[[]string]{V: []string{}},
		StartsAt:    p.StartsAt,
		VoteEndsAt:  p.StartsAt.Add(p.Vote),
		EndsAt:      p.StartsAt.Add(p.Vote + p.Hunt),
	}
	err = s.DB.Tx(ctx, func(tx *models.DB) error {
		busy, err := tx.Hunts.Where(ant.In(&models.Hunts.Status, open...)).Exists(ctx)
		if err != nil {
			return err
		}
		if busy {
			return Refused("Another hunt is still open: cancel it or wait for its end.")
		}
		if err := tx.Hunts.Insert(ctx, h); err != nil {
			return err
		}
		return record(ctx, tx, adminID, h, "create_hunt")
	})
	if err != nil {
		return nil, err
	}
	return h, nil
}

func record(ctx context.Context, tx *models.DB, adminID string, h *models.Hunt, what string) error {
	return ledger.Record(ctx, tx, ledger.Event{
		Kind:          ledger.KindAdminOther,
		Source:        ledger.SourceAdmin,
		PlayerID:      adminID,
		OtherPlayerID: adminID,
		RefID:         h.ID.String(),
		Data:          map[string]any{"what": what, "hunt": h.Name},
	})
}

// change edits an open hunt under its lock.
func (s *Service) change(ctx context.Context, adminID string, id uuid.UUID, what string, do func(h *models.Hunt, now time.Time) error) error {
	return s.DB.Tx(ctx, func(tx *models.DB) error {
		h, err := tx.Hunts.Where(ant.Eq(&models.Hunts.ID, id)).ForUpdate().Single(ctx)
		if models.IsNotFound(err) {
			return Refused("This hunt does not exist.")
		}
		if err != nil {
			return err
		}
		if !slices.Contains(open, h.Status) {
			return Refused("This hunt is over.")
		}
		if err := do(h, time.Now()); err != nil {
			return err
		}
		if err := save(ctx, tx, h); err != nil {
			return err
		}
		return record(ctx, tx, adminID, h, what)
	})
}

func save(ctx context.Context, tx *models.DB, h *models.Hunt) error {
	_, err := tx.Hunts.UpdateMany(ctx, []*models.Hunt{h},
		ant.F(&models.Hunts.Status),
		ant.F(&models.Hunts.Goals),
		ant.F(&models.Hunts.Ranking),
		ant.F(&models.Hunts.Reached),
		ant.F(&models.Hunts.StartsAt),
		ant.F(&models.Hunts.VoteEndsAt),
		ant.F(&models.Hunts.EndsAt),
		ant.F(&models.Hunts.RalliedAt),
	)
	return err
}

// SetGoals changes how many wins the goals take, when players turn out
// faster or slower than planned. Their number stays, and so do the ones
// already reached.
func (s *Service) SetGoals(ctx context.Context, adminID string, id uuid.UUID, goals []int) error {
	return s.change(ctx, adminID, id, "set_hunt_goals", func(h *models.Hunt, _ time.Time) error {
		if err := checkGoals(goals); err != nil {
			return err
		}
		if len(goals) != len(h.Goals.V) || !slices.Equal(goals[:h.Reached], h.Goals.V[:h.Reached]) {
			return Refused("Keep as many goals as before, and leave the reached ones alone.")
		}
		h.Goals.V = goals
		return nil
	})
}

// Skip ends the current phase now; the next tick opens the next one, and the
// later phases keep their length.
func (s *Service) Skip(ctx context.Context, adminID string, id uuid.UUID) error {
	return s.change(ctx, adminID, id, "skip_hunt_phase", func(h *models.Hunt, now time.Time) error {
		skip(h, now)
		return nil
	})
}

func skip(h *models.Hunt, now time.Time) {
	switch h.Status {
	case models.HuntScheduled:
		early := h.StartsAt.Sub(now)
		h.StartsAt, h.VoteEndsAt, h.EndsAt = now, h.VoteEndsAt.Add(-early), h.EndsAt.Add(-early)
	case models.HuntVoting:
		early := h.VoteEndsAt.Sub(now)
		h.VoteEndsAt, h.EndsAt = now, h.EndsAt.Add(-early)
	case models.HuntRunning:
		if now.Before(h.EndsAt) {
			h.EndsAt = now
		}
	}
}

// Cancel ends a hunt with nothing more released or announced. Teams already
// released stay out.
func (s *Service) Cancel(ctx context.Context, adminID string, id uuid.UUID) error {
	return s.change(ctx, adminID, id, "cancel_hunt", func(h *models.Hunt, _ time.Time) error {
		h.Status = models.HuntCanceled
		return nil
	})
}

// Vote records a player's teams, replacing what they voted before.
func (s *Service) Vote(ctx context.Context, id uuid.UUID, playerID string, teams []string) error {
	return s.DB.Tx(ctx, func(tx *models.DB) error {
		// Shared, so votes do not wait for each other but the count does.
		h, err := tx.Hunts.Where(ant.Eq(&models.Hunts.ID, id)).ForShare().Single(ctx)
		if models.IsNotFound(err) {
			return Refused("This vote is over.")
		}
		if err != nil {
			return err
		}
		if h.Status != models.HuntVoting || !time.Now().Before(h.VoteEndsAt) {
			return Refused("This vote is over.")
		}
		if len(teams) == 0 || len(teams) > len(h.Goals.V) {
			return Refused(fmt.Sprintf("Pick 1 to %d teams.", len(h.Goals.V)))
		}
		for i, team := range teams {
			if !slices.Contains(h.Teams.V, team) || slices.Contains(teams[:i], team) {
				return Refused("That team is not in this vote.")
			}
		}
		_, err = tx.HuntVotes.Upsert(ctx,
			&models.HuntVote{HuntID: id, PlayerID: playerID, Teams: ant.JSON[[]string]{V: teams}},
			ant.OnConflict(&models.HuntVotes.HuntID).And(ant.F(&models.HuntVotes.PlayerID)),
		)
		return err
	})
}

// State is where a hunt stands.
type State struct {
	Hunt *models.Hunt
	// Votes is how many players picked each team of the ballot.
	Votes  map[string]int
	Voters int
	// Wins is how many arenas were won for the hunt.
	Wins int
}

// Current is the hunt players should see: the one that is voting or
// hunting, else the last one for two days after its end, else nil.
func Current(ctx context.Context, db *models.DB) (*State, error) {
	now := time.Now()
	h, err := db.Hunts.
		Where(ant.In(&models.Hunts.Status, models.HuntVoting, models.HuntRunning)).
		First(ctx)
	if models.IsNotFound(err) {
		h, err = db.Hunts.
			Where(ant.Eq(&models.Hunts.Status, models.HuntFinished), ant.Gt(&models.Hunts.UpdatedAt, now.Add(-shownAfter))).
			OrderByDesc(&models.Hunts.UpdatedAt).
			First(ctx)
	}
	if models.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return StateOf(ctx, db, h)
}

// StateOf counts a hunt's votes and wins.
func StateOf(ctx context.Context, db *models.DB, h *models.Hunt) (*State, error) {
	votes, err := db.HuntVotes.Where(ant.Eq(&models.HuntVotes.HuntID, h.ID)).All(ctx)
	if err != nil {
		return nil, err
	}
	s := &State{Hunt: h, Votes: tally(votes), Voters: len(votes)}
	if h.Status == models.HuntRunning || h.Status == models.HuntFinished {
		if s.Wins, err = wins(ctx, db, h); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func tally(votes []*models.HuntVote) map[string]int {
	out := map[string]int{}
	for _, v := range votes {
		for _, team := range v.Teams.V {
			out[team]++
		}
	}
	return out
}

// rank orders the ballot by votes, ties in ballot order.
func rank(ballot []string, votes map[string]int) []string {
	out := slices.Clone(ballot)
	slices.SortStableFunc(out, func(a, b string) int { return votes[b] - votes[a] })
	return out
}

// wonArenas is every arena won for the hunt: the ones that appeared while it
// ran, even when they fell just after its end.
func wonArenas(db *models.DB, h *models.Hunt) *ant.Query[models.Arena] {
	return db.Arenas.Where(
		ant.Eq(&models.Arenas.Status, models.ArenaWon),
		ant.Gte(&models.Arenas.CreatedAt, h.VoteEndsAt),
		ant.Lt(&models.Arenas.CreatedAt, h.EndsAt),
	)
}

func wins(ctx context.Context, db *models.DB, h *models.Hunt) (int, error) {
	n, err := wonArenas(db, h).Count(ctx)
	return int(n), err
}

// fighters is who earned a share of an arena won for the hunt.
func fighters(ctx context.Context, db *models.DB, h *models.Hunt) ([]string, error) {
	won, err := wonArenas(db, h).All(ctx)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, a := range won {
		fights, err := db.PveFights.Where(ant.Eq(&models.PveFights.ArenaID, &a.ID)).All(ctx)
		if err != nil {
			return nil, err
		}
		for _, share := range arenas.Shares(fights, a.MaxHealth) {
			ids = append(ids, share.PlayerID)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

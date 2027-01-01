package hunts

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func TestPlanCheck(t *testing.T) {
	now := time.Now()
	held := []string{"A", "B", "C"}
	good := func() Plan {
		return Plan{Name: "Hunt", Teams: []string{"A", "B", "C"}, Goals: []int{5, 10}, StartsAt: now, Vote: 72 * time.Hour, Hunt: 168 * time.Hour}
	}
	if err := good().check(held, now); err != nil {
		t.Fatal(err)
	}
	for name, spoil := range map[string]func(*Plan){
		"no name":            func(p *Plan) { p.Name = "" },
		"short vote":         func(p *Plan) { p.Vote = time.Minute },
		"long hunt":          func(p *Plan) { p.Hunt = MaxPhase + 1 },
		"past start":         func(p *Plan) { p.StartsAt = now.Add(-time.Hour) },
		"released team":      func(p *Plan) { p.Teams[0] = "Z" },
		"team twice":         func(p *Plan) { p.Teams[0] = "B" },
		"more goals":         func(p *Plan) { p.Goals = []int{1, 2, 3, 4} },
		"no goals":           func(p *Plan) { p.Goals = nil },
		"goals not rising":   func(p *Plan) { p.Goals = []int{5, 5} },
		"goal without a win": func(p *Plan) { p.Goals = []int{0, 5} },
	} {
		p := good()
		spoil(&p)
		if p.check(held, now) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRankBreaksTiesInBallotOrder(t *testing.T) {
	got := rank([]string{"A", "B", "C", "D"}, map[string]int{"C": 3, "B": 1, "D": 1})
	if want := []string{"C", "B", "D", "A"}; !slices.Equal(got, want) {
		t.Errorf("rank = %v, want %v", got, want)
	}
}

func TestRallyDue(t *testing.T) {
	start := time.Date(2027, 1, 8, 18, 0, 0, 0, time.UTC)
	end := start.Add(7 * 24 * time.Hour)
	last := func(d time.Duration) *time.Time { at := start.Add(d); return &at }
	for _, c := range []struct {
		name    string
		at      time.Duration
		rallied *time.Time
		due     bool
		finale  bool
	}{
		{"opening", time.Minute, nil, true, false},
		{"opening again", 2 * time.Minute, last(time.Minute), false, false},
		{"before the next day", 23 * time.Hour, last(time.Minute), false, false},
		{"next day", 24*time.Hour + time.Minute, last(time.Minute), true, false},
		{"missed by an outage", 26 * time.Hour, last(time.Minute), false, false},
		{"finale", 7*24*time.Hour - time.Hour + time.Minute, last(6 * 24 * time.Hour), true, true},
		{"finale again", 7*24*time.Hour - 50*time.Minute, last(7*24*time.Hour - 59*time.Minute), false, false},
		{"after the end", 7 * 24 * time.Hour, nil, false, false},
	} {
		h := &models.Hunt{VoteEndsAt: start, EndsAt: end, RalliedAt: c.rallied}
		slot, finale := rallyDue(h, start.Add(c.at))
		if !slot.IsZero() != c.due || finale != c.finale {
			t.Errorf("%s: slot %v, finale %v", c.name, slot, finale)
		}
	}
}

func TestSkipKeepsTheLaterPhases(t *testing.T) {
	now := time.Now()
	h := &models.Hunt{Status: models.HuntVoting, VoteEndsAt: now.Add(10 * time.Hour), EndsAt: now.Add(34 * time.Hour)}
	skip(h, now)
	if !h.VoteEndsAt.Equal(now) || !h.EndsAt.Equal(now.Add(24*time.Hour)) {
		t.Errorf("vote ends %v, hunt ends %v", h.VoteEndsAt.Sub(now), h.EndsAt.Sub(now))
	}
}

func TestNotices(t *testing.T) {
	h := &models.Hunt{
		Name: "Winter hunt", Status: models.HuntVoting,
		Teams: ant.JSON[[]string]{V: []string{"A", "B", "C"}}, Goals: ant.JSON[[]int]{V: []int{5, 10}},
		VoteEndsAt: time.Now().Add(time.Hour), EndsAt: time.Now().Add(2 * time.Hour),
	}
	s := &State{Hunt: h, Votes: map[string]int{}}
	due := func(notice string, goal int) bool {
		_, ok := Notice(s, notice, goal, 0, nil)
		return ok
	}
	if !due(noticeVote, 0) || due(noticeHunt, 0) || due(noticeGoal, 0) || due(noticeEnd, 0) {
		t.Error("only the vote is due while voting")
	}
	h.Status, h.Ranking.V, h.Reached, s.Wins = models.HuntRunning, []string{"B", "A"}, 1, 6
	if !due(noticeHunt, 0) || !due(noticeGoal, 0) || due(noticeGoal, 1) || due(noticeEnd, 0) {
		t.Error("the hunt and its first goal are due, not the second nor the end")
	}
	if text := Describe(s); !strings.Contains(text, "**6/10**") || !strings.Contains(text, "✅ **B** at 5 wins") {
		t.Errorf("Describe = %q", text)
	}
}

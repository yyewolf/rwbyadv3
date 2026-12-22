package monitoring

import (
	"context"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/web/api"
)

// funnelStep is one step of the onboarding funnel: how many of the
// cohort's players reached it.
type funnelStep struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// onboardingOutput is the onboarding page's data: the players who started
// in the range, the door they came in through, and how far they got.
type onboardingOutput struct {
	// Started is the cohort: the players created in the range.
	Started int64 `json:"started"`
	// Doors splits the cohort by where they started: "command" (/begin),
	// "activity" (the Activity's welcome), "unknown" (before the doors
	// were recorded).
	Doors map[string]int64 `json:"doors"`
	// Steps is the funnel in play order, each counted over the cohort.
	Steps []funnelStep `json:"steps"`
}

// onboarding reads the funnel of the players who started in the range.
// Every step is read from what the player did, whatever the screen: a card
// owned or a box opened, a solo Grimm fight, a dungeon run, an expedition,
// and a day of activity after the day they started (player_days, written
// by every command and Activity request).
func (h *Handler) onboarding(ctx context.Context, in *rangeInput) (*api.Output[onboardingOutput], error) {
	start, all, err := parseRange(in.Range)
	if err != nil {
		return nil, api.BadRequest("range must be 7d, 30d, 90d or all.")
	}
	if all {
		start = time.Time{}
	}

	row, err := ant.Raw[struct {
		Started  int64
		Command  int64
		Activity int64
		Opened   int64
		Grimm    int64
		Dungeon  int64
		Mission  int64
		Returned int64
	}](h.deps.DB, `
	WITH cohort AS (
		SELECT p.id, p.created_at,
			(SELECT e.data->>'via' FROM events e
			 WHERE e.player_id = p.id AND e.kind = 'player.joined'
			 ORDER BY e.at LIMIT 1) AS via
		FROM players p
		WHERE p.created_at >= $1
	)
	SELECT
		COUNT(*)::bigint AS started,
		COUNT(*) FILTER (WHERE via = 'command')::bigint AS command,
		COUNT(*) FILTER (WHERE via = 'activity')::bigint AS activity,
		COUNT(*) FILTER (WHERE
			EXISTS (SELECT 1 FROM events e WHERE e.player_id = c.id AND e.kind = 'box.opened')
			OR EXISTS (SELECT 1 FROM cards k WHERE k.player_id = c.id))::bigint AS opened,
		COUNT(*) FILTER (WHERE EXISTS (
			SELECT 1 FROM pve_fights f WHERE f.player_id = c.id AND f.kind = 'solo'))::bigint AS grimm,
		COUNT(*) FILTER (WHERE EXISTS (
			SELECT 1 FROM dungeons d WHERE d.player_id = c.id))::bigint AS dungeon,
		COUNT(*) FILTER (WHERE EXISTS (
			SELECT 1 FROM expeditions x WHERE x.player_id = c.id))::bigint AS mission,
		COUNT(*) FILTER (WHERE EXISTS (
			SELECT 1 FROM player_days pd
			WHERE pd.player_id = c.id AND pd.day > (c.created_at AT TIME ZONE 'UTC')::date))::bigint AS returned
	FROM cohort c`,
		start,
	).First(ctx)
	if err != nil {
		return nil, handleErr("could not read the onboarding funnel", err)
	}

	return api.OK(onboardingOutput{
		Started: row.Started,
		Doors: map[string]int64{
			"command":  row.Command,
			"activity": row.Activity,
			"unknown":  row.Started - row.Command - row.Activity,
		},
		Steps: []funnelStep{
			{Key: "started", Label: "Started", Count: row.Started},
			{Key: "box", Label: "Opened a box", Count: row.Opened},
			{Key: "grimm", Label: "Fought a Grimm", Count: row.Grimm},
			{Key: "dungeon", Label: "Ran a dungeon", Count: row.Dungeon},
			{Key: "mission", Label: "Sent a mission", Count: row.Mission},
			{Key: "returned", Label: "Came back another day", Count: row.Returned},
		},
	}), nil
}

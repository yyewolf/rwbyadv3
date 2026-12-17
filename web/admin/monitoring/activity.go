package monitoring

import (
	"context"
	"sort"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
)

// commandUse is one command's total over the range.
type commandUse struct {
	Name  string  `json:"name"`
	Count float64 `json:"count"`
}

// gameStats are one game mode's counts and win rate over the range, read
// from the mode's own table: games played, wins, and wins over games.
type gameStats struct {
	Games   int64   `json:"games"`
	Wins    int64   `json:"wins"`
	WinRate float64 `json:"winRate"`
}

// activityOutput is the activity page's data over the asked range: the
// command usage, the launch and player series from the rollups, and each
// game mode's outcome counts from its table.
type activityOutput struct {
	Commands         []commandUse `json:"commands"`
	ActivityLaunches []countPoint `json:"activityLaunches"`
	ActivePlayers    []countPoint `json:"activePlayers"`
	NewPlayers       []countPoint `json:"newPlayers"`
	Dungeon          gameStats    `json:"dungeon"`
	Duel             gameStats    `json:"duel"`
	Arena            gameStats    `json:"arena"`
	Pve              gameStats    `json:"pve"`
}

// activity reads the range's usage from the daily rollups and each game
// mode's outcomes from its own table. A duel counts as a game whatever its
// state, and a win only when it finished with a winner — a finished duel
// without one is a draw. PvE covers the solo fights; the fights of an arena
// raid sit in the same table under the arena kind and belong to the arena's
// own section.
func (h *Handler) activity(ctx context.Context, in *rangeInput) (*api.Output[activityOutput], error) {
	start, all, err := parseRange(in.Range)
	if err != nil {
		return nil, api.BadRequest("range must be 7d, 30d, 90d or all.")
	}
	if all {
		start = time.Time{}
	}

	days, ordered, err := loadDayStats(ctx, h.deps.DB, start)
	if err != nil {
		return nil, handleErr("could not read the daily stats", err)
	}

	out := &activityOutput{
		ActivityLaunches: make([]countPoint, 0, len(ordered)),
		ActivePlayers:    make([]countPoint, 0, len(ordered)),
		NewPlayers:       make([]countPoint, 0, len(ordered)),
	}

	commands := map[string]float64{}
	for _, day := range ordered {
		stats := days[day.Format(time.DateOnly)]

		out.ActivityLaunches = append(out.ActivityLaunches, countPoint{
			Day:   day.Format(time.DateOnly),
			Count: stats[statKey{"activity_launch", ""}],
		})
		out.ActivePlayers = append(out.ActivePlayers, countPoint{
			Day:   day.Format(time.DateOnly),
			Count: stats[statKey{"players.active", ""}],
		})
		out.NewPlayers = append(out.NewPlayers, countPoint{
			Day:   day.Format(time.DateOnly),
			Count: stats[statKey{"players.new", ""}],
		})

		for k, v := range stats {
			if k.metric == "command" {
				commands[k.dimension] += v
			}
		}
	}

	// Most used first, ties by name, so the list is stable.
	out.Commands = make([]commandUse, 0, len(commands))
	for name, count := range commands {
		out.Commands = append(out.Commands, commandUse{Name: name, Count: count})
	}
	sort.Slice(out.Commands, func(i, j int) bool {
		if out.Commands[i].Count != out.Commands[j].Count {
			return out.Commands[i].Count > out.Commands[j].Count
		}
		return out.Commands[i].Name < out.Commands[j].Name
	})

	if out.Dungeon, err = h.tableStats(ctx, start, "dungeons", "status", string(models.DungeonWon)); err != nil {
		return nil, err
	}
	if out.Arena, err = h.tableStats(ctx, start, "arenas", "status", string(models.ArenaWon)); err != nil {
		return nil, err
	}
	if out.Pve, err = h.pveStats(ctx, start); err != nil {
		return nil, err
	}
	if out.Duel, err = h.duelStats(ctx, start); err != nil {
		return nil, err
	}

	return api.OK(*out), nil
}

// tableStats counts one mode's games and wins over the window in the mode's
// own table: every row created since start, and the wins among them.
func (h *Handler) tableStats(ctx context.Context, start time.Time, table, statusColumn, won string) (gameStats, error) {
	var stats gameStats

	n, err := ant.Raw[struct{ N int64 }](h.deps.DB,
		`SELECT COUNT(*)::bigint AS n FROM `+table+` WHERE created_at >= $1`, start,
	).First(ctx)
	if err != nil {
		return stats, handleErr("could not count the "+table, err)
	}
	stats.Games = n.N

	wins, err := ant.Raw[struct{ N int64 }](h.deps.DB,
		`SELECT COUNT(*)::bigint AS n FROM `+table+` WHERE created_at >= $1 AND `+statusColumn+` = $2`, start, won,
	).First(ctx)
	if err != nil {
		return stats, handleErr("could not count the "+table+" wins", err)
	}
	stats.Wins = wins.N
	stats.WinRate = rate(stats.Wins, stats.Games)
	return stats, nil
}

// pveStats counts the solo fights and their wins; the fights of an arena
// raid are not solo games.
func (h *Handler) pveStats(ctx context.Context, start time.Time) (gameStats, error) {
	var stats gameStats

	n, err := ant.Raw[struct{ N int64 }](h.deps.DB,
		`SELECT COUNT(*)::bigint AS n FROM pve_fights WHERE kind = 'solo' AND created_at >= $1`, start,
	).First(ctx)
	if err != nil {
		return stats, handleErr("could not count the PvE fights", err)
	}
	stats.Games = n.N

	wins, err := ant.Raw[struct{ N int64 }](h.deps.DB,
		`SELECT COUNT(*)::bigint AS n FROM pve_fights WHERE kind = 'solo' AND created_at >= $1 AND result = 'win'`, start,
	).First(ctx)
	if err != nil {
		return stats, handleErr("could not count the PvE wins", err)
	}
	stats.Wins = wins.N
	stats.WinRate = rate(stats.Wins, stats.Games)
	return stats, nil
}

// duelStats counts the duels and their wins: a duel with a winner is a win,
// a finished one without is a draw, and the rest are still being fought.
func (h *Handler) duelStats(ctx context.Context, start time.Time) (gameStats, error) {
	var stats gameStats

	n, err := ant.Raw[struct{ N int64 }](h.deps.DB,
		`SELECT COUNT(*)::bigint AS n FROM duels WHERE created_at >= $1`, start,
	).First(ctx)
	if err != nil {
		return stats, handleErr("could not count the duels", err)
	}
	stats.Games = n.N

	wins, err := ant.Raw[struct{ N int64 }](h.deps.DB,
		`SELECT COUNT(*)::bigint AS n FROM duels WHERE created_at >= $1 AND winner_id IS NOT NULL`, start,
	).First(ctx)
	if err != nil {
		return stats, handleErr("could not count the duel wins", err)
	}
	stats.Wins = wins.N
	stats.WinRate = rate(stats.Wins, stats.Games)
	return stats, nil
}

// rate is wins over games, 0 with no games.
func rate(wins, games int64) float64 {
	if games == 0 {
		return 0
	}
	return float64(wins) / float64(games)
}

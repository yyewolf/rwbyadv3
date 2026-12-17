package monitoring

import (
	"context"
	"time"

	"github.com/yyewolf/rwbyadv3/web/api"
)

// overviewHeadline is the row of headline numbers at the top of the page:
// the live supply and activity of today, and the reconciliation state.
type overviewHeadline struct {
	Players         int64   `json:"players"`
	ActiveToday     float64 `json:"activeToday"`
	NewToday        float64 `json:"newToday"`
	SupplyLiens     float64 `json:"supplyLiens"`
	SupplyDust      float64 `json:"supplyDust"`
	CardsAlive      float64 `json:"cardsAlive"`
	ReconMismatched float64 `json:"reconMismatched"`
	ReconDriftLiens float64 `json:"reconDriftLiens"`
	ReconDriftDust  float64 `json:"reconDriftDust"`
}

// overviewOutput is the overview page's data: the headline numbers and the
// last 30 days of supply, net flow, active and new players, today included
// live so the page is never a day behind.
type overviewOutput struct {
	Headline overviewHeadline `json:"headline"`
	Supply   []currencyPoint  `json:"supply"`
	NetFlow  []currencyPoint  `json:"netFlow"`
	Active   []countPoint     `json:"activePlayers"`
	New      []countPoint     `json:"newPlayers"`
}

// overviewDays is how far back the overview's sparklines reach.
const overviewDays = 30

// overview reads the last 30 days of daily_stats plus today's live values.
// The daily rollup never stores a net-flow row; it is the day's in rows
// plus its out rows, whose values are already negative.
func (h *Handler) overview(ctx context.Context, _ *struct{}) (*api.Output[overviewOutput], error) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	days, ordered, err := loadDayStats(ctx, h.deps.DB, today.AddDate(0, 0, -(overviewDays-1)))
	if err != nil {
		return nil, handleErr("could not read the daily stats", err)
	}

	out := &overviewOutput{
		Supply:  make([]currencyPoint, 0, len(ordered)),
		NetFlow: make([]currencyPoint, 0, len(ordered)),
		Active:  make([]countPoint, 0, len(ordered)),
		New:     make([]countPoint, 0, len(ordered)),
	}

	todayStats := days[today.Format(time.DateOnly)]
	for _, day := range ordered {
		stats := days[day.Format(time.DateOnly)]

		out.Supply = append(out.Supply, currencyPoint{
			Day:   day.Format(time.DateOnly),
			Liens: stats[statKey{"supply.liens", ""}],
			Dust:  stats[statKey{"supply.dust", ""}],
		})
		out.NetFlow = append(out.NetFlow, currencyPoint{
			Day:   day.Format(time.DateOnly),
			Liens: netOf(stats, "liens"),
			Dust:  netOf(stats, "dust"),
		})
		out.Active = append(out.Active, countPoint{
			Day:   day.Format(time.DateOnly),
			Count: stats[statKey{"players.active", ""}],
		})
		out.New = append(out.New, countPoint{
			Day:   day.Format(time.DateOnly),
			Count: stats[statKey{"players.new", ""}],
		})
	}

	// The headline numbers come from today's live rows, plus the player
	// count the rollups do not keep. The alive cards are the sum of the
	// snapshot's per-rarity rows.
	headline := overviewHeadline{
		Players:         playersCount(ctx, h),
		ActiveToday:     todayStats[statKey{"players.active", ""}],
		NewToday:        todayStats[statKey{"players.new", ""}],
		SupplyLiens:     todayStats[statKey{"supply.liens", ""}],
		SupplyDust:      todayStats[statKey{"supply.dust", ""}],
		ReconMismatched: todayStats[statKey{"recon.mismatched_players", ""}],
		ReconDriftLiens: todayStats[statKey{"recon.drift_liens", ""}],
		ReconDriftDust:  todayStats[statKey{"recon.drift_dust", ""}],
	}
	for k, v := range todayStats {
		if k.metric == "cards.alive" {
			headline.CardsAlive += v
		}
	}
	out.Headline = headline

	return api.OK(*out), nil
}

// netOf is one currency's net flow of a day: the sum of the day's in and
// out rows over every source, whose out values are already negative.
func netOf(stats dayStats, currency string) float64 {
	net := 0.0
	for k, v := range stats {
		switch k.metric {
		case currency + ".in", currency + ".out":
			net += v
		}
	}
	return net
}

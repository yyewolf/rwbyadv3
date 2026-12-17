package monitoring

import (
	"context"
	"sort"
	"time"

	"github.com/yyewolf/rwbyadv3/web/api"
)

// rangeInput is the range parameter the ranged series endpoints share.
type rangeInput struct {
	Range string `query:"range" doc:"How far back: 7d, 30d, 90d or all. 30d by default"`
}

// economyPoint is one day's supply, the pair of currency sums the rollup
// chained from the day before.
type supplyPoint = currencyPoint

// flowPoint is one day's liens in and out for one source, as the rollup
// stored them: in is what faucets paid (≥ 0), out what sinks took (≤ 0).
type flowPoint struct {
	Day    string  `json:"day"`
	Source string  `json:"source"`
	In     float64 `json:"in"`
	Out    float64 `json:"out"`
}

// percentilePoint is one day's balance distribution snapshot, in liens.
type percentilePoint struct {
	Day string  `json:"day"`
	P50 float64 `json:"p50"`
	P90 float64 `json:"p90"`
	P99 float64 `json:"p99"`
}

// economyOutput is the economy page's data over the asked range, today
// included live.
type economyOutput struct {
	Supply      []supplyPoint     `json:"supply"`
	Flows       []flowPoint       `json:"flows"`
	Percentiles []percentilePoint `json:"percentiles"`
}

// economy reads the supply, the per-source flows and the balance
// percentiles for the asked range. Flows cover the liens, the currency the
// faucets and sinks move; the dust supply sits in the supply points.
func (h *Handler) economy(ctx context.Context, in *rangeInput) (*api.Output[economyOutput], error) {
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

	out := &economyOutput{
		Supply:      make([]supplyPoint, 0, len(ordered)),
		Percentiles: make([]percentilePoint, 0, len(ordered)),
		Flows:       make([]flowPoint, 0),
	}

	for _, day := range ordered {
		stats := days[day.Format(time.DateOnly)]

		out.Supply = append(out.Supply, supplyPoint{
			Day:   day.Format(time.DateOnly),
			Liens: stats[statKey{"supply.liens", ""}],
			Dust:  stats[statKey{"supply.dust", ""}],
		})
		out.Percentiles = append(out.Percentiles, percentilePoint{
			Day: day.Format(time.DateOnly),
			P50: stats[statKey{"balance.p50", ""}],
			P90: stats[statKey{"balance.p90", ""}],
			P99: stats[statKey{"balance.p99", ""}],
		})

		// The flow sources of the day: what liens.in and liens.out rows
		// name. A source with only one direction gets a zero on the other.
		sources := map[string]struct{}{}
		for k := range stats {
			switch k.metric {
			case "liens.in", "liens.out":
				sources[k.dimension] = struct{}{}
			}
		}
		for source := range sources {
			out.Flows = append(out.Flows, flowPoint{
				Day:    day.Format(time.DateOnly),
				Source: source,
				In:     stats[statKey{"liens.in", source}],
				Out:    stats[statKey{"liens.out", source}],
			})
		}
	}

	sortFlows(out.Flows)
	return api.OK(*out), nil
}

// sortFlows orders the flow points by day, then source, so the series is
// stable for the charts and the tests.
func sortFlows(flows []flowPoint) {
	sort.Slice(flows, func(i, j int) bool {
		if flows[i].Day != flows[j].Day {
			return flows[i].Day < flows[j].Day
		}
		return flows[i].Source < flows[j].Source
	})
}

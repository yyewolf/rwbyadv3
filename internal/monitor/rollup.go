package monitor

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// The nightly rollup turns the events, usage counts, player days and error
// logs of one UTC day into daily_stats rows, checks every player's balances
// against their event sums, and caps error_logs. It runs just after midnight
// (registered in internal/app), and the dashboard computes today live with
// Today, so it is never a day behind.

// eventMetricsSQL computes the day's flow and count metrics from events in
// one pass: money in and out by source (only liens.change and dust.change
// rows count — escrow carries a zero delta and the opening source is not a
// flow), players who joined, cards created per rarity and released, boxes
// opened per type, market sales and volume (a sale is a listing.sold, one
// row per side so the ref counts and prices once, or an auction.won, one
// row per auction), trades accepted (likewise one row per side) and the
// upgrade spend. Player-to-player transfers — the paired rows ledger.Transfer
// and PayFromEscrow write, a −amount and a +amount each naming the other,
// with source trade, market or auction — are left out of the flows: moving
// money between players is neither a faucet nor a sink. Rows with a
// counterparty under any other source, such as an admin give, still count,
// and so does every sink with no counterparty, such as the market fee. $1 is
// the day's start and $2 its end.
const eventMetricsSQL = `
SELECT 'liens.in' AS metric, source AS dimension, SUM(liens_delta)::double precision AS value
FROM events
WHERE kind = 'liens.change' AND source <> 'opening' AND liens_delta > 0
  AND NOT (other_player_id IS NOT NULL AND source IN ('trade','market','auction'))
  AND at >= $1 AND at < $2
GROUP BY source
UNION ALL
SELECT 'liens.out', source, SUM(liens_delta)::double precision
FROM events
WHERE kind = 'liens.change' AND source <> 'opening' AND liens_delta < 0
  AND NOT (other_player_id IS NOT NULL AND source IN ('trade','market','auction'))
  AND at >= $1 AND at < $2
GROUP BY source
UNION ALL
SELECT 'dust.in', source, SUM(dust_delta)::double precision
FROM events
WHERE kind = 'dust.change' AND source <> 'opening' AND dust_delta > 0 AND at >= $1 AND at < $2
GROUP BY source
UNION ALL
SELECT 'dust.out', source, SUM(dust_delta)::double precision
FROM events
WHERE kind = 'dust.change' AND source <> 'opening' AND dust_delta < 0 AND at >= $1 AND at < $2
GROUP BY source
UNION ALL
SELECT 'players.new', '', COUNT(DISTINCT player_id)::double precision
FROM events
WHERE kind = 'player.joined' AND at >= $1 AND at < $2
UNION ALL
SELECT 'cards.created', COALESCE(data->>'rarity', ''), COUNT(*)::double precision
FROM events
WHERE kind = 'card.created' AND at >= $1 AND at < $2
GROUP BY COALESCE(data->>'rarity', '')
UNION ALL
SELECT 'cards.released', '', COUNT(*)::double precision
FROM events
WHERE kind = 'card.released' AND at >= $1 AND at < $2
UNION ALL
SELECT 'boxes.opened', COALESCE(data->>'box', ''), COUNT(*)::double precision
FROM events
WHERE kind = 'box.opened' AND at >= $1 AND at < $2
GROUP BY COALESCE(data->>'box', '')
UNION ALL
SELECT 'market.sales', '', (COUNT(DISTINCT CASE WHEN kind = 'listing.sold' THEN ref_id END)
       + COUNT(CASE WHEN kind = 'auction.won' THEN 1 END))::double precision
FROM events
WHERE kind IN ('listing.sold', 'auction.won') AND ref_id IS NOT NULL AND at >= $1 AND at < $2
UNION ALL
SELECT 'market.volume', '', COALESCE(SUM(s.price), 0)::double precision
FROM (
    (
        SELECT DISTINCT ON (ref_id) (data->>'price')::bigint AS price
        FROM events
        WHERE kind = 'listing.sold' AND ref_id IS NOT NULL AND at >= $1 AND at < $2
        ORDER BY ref_id
    )
    UNION ALL
    SELECT (data->>'price')::bigint AS price
    FROM events
    WHERE kind = 'auction.won' AND ref_id IS NOT NULL
      AND data->>'price' IS NOT NULL AND at >= $1 AND at < $2
) s
UNION ALL
SELECT 'trades.accepted', '', COUNT(DISTINCT ref_id)::double precision
FROM events
WHERE kind = 'trade.accepted' AND ref_id IS NOT NULL AND at >= $1 AND at < $2
UNION ALL
SELECT 'upgrade.spent', '', COALESCE(-SUM(liens_delta), 0)::double precision
FROM events
WHERE kind = 'liens.change' AND source = 'upgrade' AND liens_delta < 0 AND at >= $1 AND at < $2`

// usageCountsSQL copies the day's usage_counts into metrics: each command's
// count under its name, and every activity launch collapsed into one row.
const usageCountsSQL = `
SELECT kind AS metric,
       CASE WHEN kind = 'command' THEN name ELSE '' END AS dimension,
       SUM("count")::double precision AS value
FROM usage_counts
WHERE day = $1::date
GROUP BY kind, CASE WHEN kind = 'command' THEN name ELSE '' END`

// liveSupplySQL reads the balances as they are right now: the liens supply
// (the wallet plus what bids hold in escrow) and the dust supply.
const liveSupplySQL = `
SELECT COALESCE(SUM(liens + liens_in_auction), 0)::double precision AS liens,
       COALESCE(SUM(gold_stars), 0)::double precision AS dust
FROM players`

// netSQL reads the day's net balance change over every event: opening rows
// included, escrow rows among them but carrying zero deltas. $1 is the day's
// start and $2 its end.
const netSQL = `
SELECT COALESCE(SUM(liens_delta), 0)::double precision AS liens,
       COALESCE(SUM(dust_delta), 0)::double precision AS dust
FROM events
WHERE at >= $1 AND at < $2`

// afterSQL reads the net balance change recorded after the day. $1 is the
// day's end.
const afterSQL = `
SELECT COALESCE(SUM(liens_delta), 0)::double precision AS liens,
       COALESCE(SUM(dust_delta), 0)::double precision AS dust
FROM events
WHERE at >= $1`

// prevSupplySQL reads the previous day's stored supply; a currency with no
// row for that day comes back NULL. $1 is the previous day.
const prevSupplySQL = `
SELECT (SELECT value FROM daily_stats
        WHERE day = $1::date AND metric = 'supply.liens' AND dimension = '')::double precision AS liens,
       (SELECT value FROM daily_stats
        WHERE day = $1::date AND metric = 'supply.dust' AND dimension = '')::double precision AS dust`

// reconSQL compares every player's event sums to their balances over all
// events, opening rows included: the players whose sums disagree are the
// mismatches, and the drift is how far off they are in total.
const reconSQL = `
WITH sums AS (
    SELECT player_id, SUM(liens_delta) AS liens_sum, SUM(dust_delta) AS dust_sum
    FROM events
    GROUP BY player_id
)
SELECT
    COUNT(*)::double precision AS mismatched,
    COALESCE(SUM(ABS(COALESCE(s.liens_sum, 0) - (p.liens + p.liens_in_auction))), 0)::double precision AS drift_liens,
    COALESCE(SUM(ABS(COALESCE(s.dust_sum, 0) - p.gold_stars)), 0)::double precision AS drift_dust
FROM players p
LEFT JOIN sums s ON s.player_id = p.id
WHERE COALESCE(s.liens_sum, 0) <> (p.liens + p.liens_in_auction)
   OR COALESCE(s.dust_sum, 0) <> p.gold_stars`

// cardsAliveSQL snapshots the cards table by rarity, one row per rarity with
// at least one alive card.
const cardsAliveSQL = `
SELECT 'cards.alive' AS metric, rarity::text AS dimension, COUNT(*)::double precision AS value
FROM cards
GROUP BY rarity`

// balancePercentiles are the balance distribution snapshots, computed at run
// time; percentile_cont interpolates between players.
var balancePercentiles = []struct {
	metric string
	sql    string
}{
	{"balance.p50", `SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY liens + liens_in_auction) AS value FROM players`},
	{"balance.p90", `SELECT percentile_cont(0.9) WITHIN GROUP (ORDER BY liens + liens_in_auction) AS value FROM players`},
	{"balance.p99", `SELECT percentile_cont(0.99) WITHIN GROUP (ORDER BY liens + liens_in_auction) AS value FROM players`},
}

// statRow scans one metric of the raw aggregate queries.
type statRow struct {
	Metric    string
	Dimension string
	Value     float64
}

// statValue scans one nullable number.
type statValue struct {
	Value *float64
}

// balances scans one row of two currency numbers.
type balances struct {
	Liens float64
	Dust  float64
}

// prevSupply scans the previous day's stored supply; a currency the series
// has no row for is nil.
type prevSupply struct {
	Liens *float64
	Dust  *float64
}

// reconRow scans the reconciliation result.
type reconRow struct {
	Mismatched float64
	DriftLiens float64
	DriftDust  float64
}

// RollupArgs rolls one day up into daily_stats. Day is the UTC day as
// YYYY-MM-DD; empty means yesterday UTC, which is what the nightly schedule
// runs at 00:10.
type RollupArgs struct {
	Day string
}

// Kind is the River job kind.
func (RollupArgs) Kind() string { return "monitor_rollup" }

// RollupWorker computes one day's daily stats and then prunes the error
// logs. The database comes from deps at registration.
type RollupWorker struct {
	river.WorkerDefaults[RollupArgs]
	DB *models.DB
}

// Work rolls the requested day up — yesterday UTC when no day is given — and
// prunes error_logs. Both steps are safe to repeat: the rollup replaces its
// day's rows and the prune keeps the newest errorLogsKept.
func (w *RollupWorker) Work(ctx context.Context, job *river.Job[RollupArgs]) error {
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	if job.Args.Day != "" {
		parsed, err := time.Parse(time.DateOnly, job.Args.Day)
		if err != nil {
			return fmt.Errorf("monitor: bad rollup day %q: %w", job.Args.Day, err)
		}
		day = parsed
	}

	if err := Rollup(ctx, w.DB, day); err != nil {
		return err
	}
	_, err := PruneErrorLogs(ctx, w.DB)
	return err
}

// Rollup replaces one UTC day's daily_stats rows with freshly computed ones,
// in one transaction: the day's rows are deleted and the new ones inserted
// together, so a reader never sees a half-written day, and running it again
// for a day writes the same rows.
func Rollup(ctx context.Context, db *models.DB, day time.Time) error {
	if db == nil {
		return nil
	}
	day = day.UTC().Truncate(24 * time.Hour)

	return db.Tx(ctx, func(tx *models.DB) error {
		stats, err := computeDay(ctx, tx, day)
		if err != nil {
			return err
		}

		if _, err := tx.DailyStats.Where(ant.Eq(&models.DailyStats.Day, day)).Delete(ctx); err != nil {
			return err
		}
		if len(stats) == 0 {
			return nil
		}
		insert := make([]*models.DailyStat, len(stats))
		for i := range stats {
			insert[i] = &stats[i]
		}
		return tx.DailyStats.Insert(ctx, insert...)
	})
}

// Today computes the same metrics as Rollup for the current UTC day, live
// from the tables, and returns them without writing daily_stats.
func Today(ctx context.Context, db *models.DB) ([]models.DailyStat, error) {
	if db == nil {
		return nil, nil
	}
	return computeDay(ctx, db, time.Now().UTC().Truncate(24*time.Hour))
}

// computeDay builds one day's daily_stats. The day is midnight UTC; the
// event flows come from that day's window, while the supply, the balance
// percentiles, the alive cards and the reconciliation are snapshots of how
// the tables stand when this runs.
func computeDay(ctx context.Context, db *models.DB, day time.Time) ([]models.DailyStat, error) {
	dayEnd := day.Add(24 * time.Hour)
	dayKey := day.Format(time.DateOnly)

	rows := []models.DailyStat{}
	add := func(metric, dimension string, value float64) {
		rows = append(rows, models.DailyStat{Day: day, Metric: metric, Dimension: dimension, Value: value})
	}

	// The flows and counts of the day, in one pass over its events.
	flows, err := ant.Raw[statRow](db, eventMetricsSQL, day, dayEnd).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("monitor: day flows: %w", err)
	}
	for _, r := range flows {
		add(r.Metric, r.Dimension, r.Value)
	}

	// players.active: the player_days rows of the day.
	active, err := ant.Raw[statValue](db,
		`SELECT COUNT(*)::double precision AS value FROM player_days WHERE day = $1::date`, dayKey,
	).First(ctx)
	if err != nil {
		return nil, fmt.Errorf("monitor: players.active: %w", err)
	}
	if active.Value != nil {
		add("players.active", "", *active.Value)
	}

	// The command and activity launch counts, copied from usage_counts.
	usage, err := ant.Raw[statRow](db, usageCountsSQL, dayKey).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("monitor: usage counts: %w", err)
	}
	for _, r := range usage {
		add(r.Metric, r.Dimension, r.Value)
	}

	// Supply. For a day whose previous day already has a supply row, chain
	// from there: supply(day) = supply(day-1) + net(day), with net over
	// every event of the day (escrow rows carry zero deltas, so they never
	// move it). Without a previous row — the first rollup ever, or a gap in
	// the series — fall back to the live balance sum minus the deltas
	// recorded after the day: when the ledger reconciles, the live sum is
	// the opening balances plus every day's net, so subtracting everything
	// after the day leaves the supply as it stood at the day's end.
	live, err := ant.Raw[balances](db, liveSupplySQL).First(ctx)
	if err != nil {
		return nil, fmt.Errorf("monitor: live supply: %w", err)
	}
	var supplyLiens, supplyDust float64
	prev, err := ant.Raw[prevSupply](db, prevSupplySQL, day.AddDate(0, 0, -1).Format(time.DateOnly)).First(ctx)
	if err != nil {
		return nil, fmt.Errorf("monitor: previous supply: %w", err)
	}
	if prev.Liens != nil || prev.Dust != nil {
		if prev.Liens != nil {
			supplyLiens = *prev.Liens
		}
		if prev.Dust != nil {
			supplyDust = *prev.Dust
		}
		net, err := ant.Raw[balances](db, netSQL, day, dayEnd).First(ctx)
		if err != nil {
			return nil, fmt.Errorf("monitor: day net: %w", err)
		}
		supplyLiens += net.Liens
		supplyDust += net.Dust
	} else {
		after, err := ant.Raw[balances](db, afterSQL, dayEnd).First(ctx)
		if err != nil {
			return nil, fmt.Errorf("monitor: changes after the day: %w", err)
		}
		supplyLiens = live.Liens - after.Liens
		supplyDust = live.Dust - after.Dust
	}
	add("supply.liens", "", supplyLiens)
	add("supply.dust", "", supplyDust)

	// The balance distribution right now: where most players sit.
	for _, p := range balancePercentiles {
		row, err := ant.Raw[statValue](db, p.sql).First(ctx)
		if err != nil {
			return nil, fmt.Errorf("monitor: %s: %w", p.metric, err)
		}
		if row.Value != nil {
			add(p.metric, "", *row.Value)
		}
	}

	// The cards alive right now, by rarity.
	alive, err := ant.Raw[statRow](db, cardsAliveSQL).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("monitor: cards.alive: %w", err)
	}
	for _, r := range alive {
		add(r.Metric, r.Dimension, r.Value)
	}

	// Reconciliation: a money path that bypassed the ledger shows up here.
	recon, err := ant.Raw[reconRow](db, reconSQL).First(ctx)
	if err != nil {
		return nil, fmt.Errorf("monitor: reconciliation: %w", err)
	}
	add("recon.mismatched_players", "", recon.Mismatched)
	add("recon.drift_liens", "", recon.DriftLiens)
	add("recon.drift_dust", "", recon.DriftDust)

	return rows, nil
}

// errorLogsKept is how many of the newest error logs the nightly prune keeps.
const errorLogsKept = 10000

// PruneErrorLogs deletes error_logs beyond the newest errorLogsKept rows —
// latest at first, ties broken by id — and returns how many it deleted.
func PruneErrorLogs(ctx context.Context, db *models.DB) (int64, error) {
	if db == nil {
		return 0, nil
	}
	return ant.Raw[any](db, `
DELETE FROM error_logs
WHERE id NOT IN (
    SELECT id FROM error_logs ORDER BY at DESC, id DESC LIMIT $1
)`, errorLogsKept).Exec(ctx)
}

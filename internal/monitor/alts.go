package monitor

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// The alt-farming score turns the ledger's last 30 days into one row per
// giver → receiver pair in pair_flags, for the dashboard's Alt farming page
// to rank. The nightly job (registered in internal/app) replaces the table
// each run just after the rollup.
//
// Given value per pair is what the giver handed the receiver beyond a fair
// exchange: liens sent across in trades, cards handed over in trades at
// their recent sale value, and whatever a market or auction buyer paid above
// the card's reference price — the median of the window's OTHER sales of the
// type, so an inflated sale cannot raise the bar it is measured against.
// What came back the other way is received, and the score favours pairs
// where the flow is one way and the giver is a weak, new account sending
// most of its own income.

// altsWindow is the rolling window the score reads: the 30 days before now,
// in UTC.
const altsWindow = 30 * 24 * time.Hour

// MinFlow is the smallest given value a pair needs before it is stored: the
// noise below it is not worth the owner's attention.
const MinFlow = 5000

// rarityDefault estimates a card's value in liens when the window has no
// sale of its type to read a median from, per rarity (0 Common to 5
// Collector). It sits between the release floor (50 + 10·level + 25·rarity,
// about 60 + 25·rarity at level 1) and the shop's box prices (875Ⱡ buys a
// classic box that mostly rolls rarities 0–2, 1,667Ⱡ a rare box that never
// rolls below 1), stepped so a Legendary card alone clears MinFlow. A rarity
// the game does not use values at 0, which counts a whole sale price as
// overpay and flags rather than hides.
var rarityDefault = map[int]int64{
	0: 150,   // Common
	1: 400,   // Uncommon
	2: 1000,  // Rare
	3: 2500,  // Very Rare
	4: 6000,  // Legendary
	5: 15000, // Collector
}

// PairSignals is what the score reads for one ordered pair: the value that
// flowed each way, the giver's income over the window, and the giver's
// weakness signals.
type PairSignals struct {
	Given           int64
	Received        int64
	GiverIncome     int64
	GiverAgeDays    int
	GiverLevel      int64
	GiverDaysActive int
}

// Score weighs one pair's signals into score = oneWay · incomeShare ·
// (1 + weakness), returning the two ratios alongside so the page can show
// them raw.
//
//   - oneWay = (Given − Received) / Given, clamped to [0, 1]; 0 when Given
//     is 0. A pair that gets as much back as it sends is not farming.
//   - incomeShare = Given / GiverIncome, clamped to [0, 1]; 1 when the
//     giver's recorded income is 0 — everything they gave came from before
//     the window, which is itself suspicious.
//   - weakness: half a point for an account younger than two weeks, a
//     quarter each for level under 10 and fewer than 7 active days.
func Score(s PairSignals) (score, oneWay, incomeShare float64) {
	if s.Given <= 0 {
		return 0, 0, 0
	}

	oneWay = clamp01(float64(s.Given-s.Received) / float64(s.Given))
	if s.GiverIncome > 0 {
		incomeShare = clamp01(float64(s.Given) / float64(s.GiverIncome))
	} else {
		incomeShare = 1
	}

	weakness := 0.0
	if s.GiverAgeDays < 14 {
		weakness += 0.5
	}
	if s.GiverLevel < 10 {
		weakness += 0.25
	}
	if s.GiverDaysActive < 7 {
		weakness += 0.25
	}

	return oneWay * incomeShare * (1 + weakness), oneWay, incomeShare
}

// clamp01 keeps a ratio inside [0, 1].
func clamp01(f float64) float64 {
	return min(max(f, 0), 1)
}

// CardValue is what a card of the given type is worth in liens: the type's
// median sale price over the window from prices — preloaded once per run by
// loadPrices — falling back to the rarity default when the type has not sold
// recently enough to have a median. ctx and db are unused today; the caller
// holds the price map.
func CardValue(ctx context.Context, db *models.DB, cardType string, rarity int, prices map[string]int64) int64 {
	if v, ok := prices[cardType]; ok {
		return v
	}
	return rarityDefault[rarity]
}

// salesSQL reads the window's card sales, one row per sale ref: a
// listing.sold ref taken once (both sides' rows carry the same price and
// type), and an auction.won ref with the type joined from the card.moved row
// written under the same auction ref, which the win's data lacks. The
// medians over these prices value cards moved in trades; the leave-one-out
// medians value the sales being scored. $1 is the window start and $2 its
// end.
const salesSQL = `
WITH sold AS (
    SELECT DISTINCT ON (ref_id) ref_id AS ref, data->>'card_type' AS type,
           (data->>'price')::bigint AS price
    FROM events
    WHERE kind = 'listing.sold' AND ref_id IS NOT NULL
      AND data->>'card_type' IS NOT NULL AND data->>'price' IS NOT NULL
      AND at >= $1 AND at <= $2
    ORDER BY ref_id
),
won AS (
    SELECT w.ref_id AS ref, m.data->>'type' AS type, (w.data->>'price')::bigint AS price
    FROM events w
    JOIN events m ON m.kind = 'card.moved' AND m.data->>'how' = 'auction'
                 AND m.ref_id = w.ref_id AND m.at >= $1 AND m.at <= $2
                 AND m.data->>'type' IS NOT NULL
    WHERE w.kind = 'auction.won' AND w.data->>'price' IS NOT NULL
      AND w.at >= $1 AND w.at <= $2
)
SELECT ref, type, price FROM sold
UNION ALL
SELECT ref, type, price FROM won`

// tradeLiensSQL sums the liens each side of a trade gave straight across:
// one trade.accepted row per side, its data carrying that side's liens.
const tradeLiensSQL = `
SELECT player_id AS giver, other_player_id AS receiver,
       COALESCE(SUM((data->>'liens')::bigint), 0) AS value
FROM events
WHERE kind = 'trade.accepted' AND other_player_id IS NOT NULL
  AND at >= $1 AND at <= $2
GROUP BY 1, 2`

// tradeCardsSQL groups the cards handed over in trades by pair, type and
// rarity: the card.moved row's player is the new owner and its
// other_player_id the giver.
const tradeCardsSQL = `
SELECT other_player_id AS giver, player_id AS receiver,
       data->>'type' AS type, (data->>'rarity')::int AS rarity,
       COUNT(*)::bigint AS cards
FROM events
WHERE kind = 'card.moved' AND data->>'how' = 'trade' AND other_player_id IS NOT NULL
  AND data->>'type' IS NOT NULL AND data->>'rarity' IS NOT NULL
  AND at >= $1 AND at <= $2
GROUP BY 1, 2, 3, 4`

// marketOverpaySQL reads one row per market sale: the card.moved row's
// player is the buyer — the new owner, who paid — and its other_player_id the
// seller who received; the price comes from the listing.sold rows under the
// same listing ref, taken once per sale. Whether the price was fair is
// decided in Go against the other sales of the type.
const marketOverpaySQL = `
WITH sold AS (
    SELECT DISTINCT ON (ref_id) ref_id, (data->>'price')::bigint AS price
    FROM events
    WHERE kind = 'listing.sold' AND ref_id IS NOT NULL
      AND data->>'card_type' IS NOT NULL AND data->>'price' IS NOT NULL
      AND at >= $1 AND at <= $2
    ORDER BY ref_id
)
SELECT m.ref_id AS ref, m.player_id AS giver, m.other_player_id AS receiver,
       m.data->>'type' AS type, (m.data->>'rarity')::int AS rarity, s.price
FROM sold s
JOIN events m ON m.kind = 'card.moved' AND m.data->>'how' = 'market'
             AND m.ref_id = s.ref_id AND m.other_player_id IS NOT NULL
             AND m.data->>'type' IS NOT NULL AND m.data->>'rarity' IS NOT NULL`

// auctionOverpaySQL reads one row per auction win: the winner paid the seller
// the bid, and the type and rarity come from the card.moved row under the
// same auction ref.
const auctionOverpaySQL = `
SELECT w.ref_id AS ref, w.player_id AS giver, w.other_player_id AS receiver,
       m.data->>'type' AS type, (m.data->>'rarity')::int AS rarity,
       (w.data->>'price')::bigint AS price
FROM events w
JOIN events m ON m.kind = 'card.moved' AND m.data->>'how' = 'auction'
             AND m.ref_id = w.ref_id AND m.at >= $1 AND m.at <= $2
             AND m.data->>'type' IS NOT NULL AND m.data->>'rarity' IS NOT NULL
WHERE w.kind = 'auction.won' AND w.other_player_id IS NOT NULL
  AND w.data->>'price' IS NOT NULL
  AND w.at >= $1 AND w.at <= $2`

// giverIncomeSQL sums each player's positive liens over the window with the
// rollup's liens.in definition: kind liens.change, the opening source left
// out.
const giverIncomeSQL = `
SELECT player_id AS giver, SUM(liens_delta) AS income
FROM events
WHERE kind = 'liens.change' AND source <> 'opening' AND liens_delta > 0
  AND at >= $1 AND at <= $2
GROUP BY 1`

// giverSignalsSQL reads each giver's weakness signals: age from the players
// row's creation, or from their first event when no row exists, their level,
// and their active days over the window's 30 completed UTC days — from its
// first day through yesterday. $1 is the givers' ids, $2 the window's first
// day and $3 the day after its last, as dates.
const giverSignalsSQL = `
SELECT g.giver,
       COALESCE(p.created_at, f.first_at) AS created,
       COALESCE(p.level, 0) AS level,
       COALESCE(d.days, 0) AS days
FROM unnest($1::text[]) AS g(giver)
LEFT JOIN players p ON p.id = g.giver
LEFT JOIN LATERAL (
    SELECT MIN(at) AS first_at FROM events WHERE player_id = g.giver
) f ON p.id IS NULL
LEFT JOIN LATERAL (
    SELECT COUNT(*)::bigint AS days FROM player_days pd
    WHERE pd.player_id = g.giver AND pd.day >= $2::date AND pd.day < $3::date
) d ON TRUE`

// salePriceRow scans one sale's ref, type and price.
type salePriceRow struct {
	Ref   string
	Type  string
	Price int64
}

// salePrice is one sale of a card type: its ref, for leaving a scored sale
// out of its own reference price, and its price.
type salePrice struct {
	ref   string
	price int64
}

// salePrices is what one run knows about the window's card sales: each
// type's individual sale prices, for the leave-one-out reference of a sale
// being scored, and each type's median over all of them, for valuing cards
// moved in trades, which are not sales.
type salePrices struct {
	perType map[string][]salePrice
	medians map[string]int64
}

// flowRow scans one pair's aggregated value.
type flowRow struct {
	Giver    string
	Receiver string
	Value    int64
}

// cardRow scans one pair's aggregated card moves.
type cardRow struct {
	Giver    string
	Receiver string
	Type     string
	Rarity   int
	Cards    int64
}

// saleRow scans one sale being scored: who paid whom, the card it was for,
// the price paid and the sale's own ref, which its reference price leaves
// out.
type saleRow struct {
	Ref      string
	Giver    string
	Receiver string
	Type     string
	Rarity   int
	Price    int64
}

// incomeRow scans one giver's income.
type incomeRow struct {
	Giver  string
	Income int64
}

// giverSignalsRow scans one giver's weakness signals.
type giverSignalsRow struct {
	Giver   string
	Created *time.Time
	Level   int64
	Days    int64
}

// giverSignals is one giver's weakness signals, as the score reads them.
type giverSignals struct {
	ageDays    int
	level      int64
	daysActive int
}

// pairKey is one ordered pair of players: giver first.
type pairKey struct {
	giver, receiver string
}

// ComputeAlts replaces pair_flags with the alt-farming score over the 30
// days before now, in one transaction: the old rows are deleted and the new
// ones inserted together, so a reader never sees a half-written table, and
// running it again writes the same rows.
//
// A pair is stored when the giver handed over at least MinFlow and the flow
// was one way — a pair that gets as much back as it sends is not farming,
// whatever its volume. Nothing else in the table survives the run.
func ComputeAlts(ctx context.Context, db *models.DB, now time.Time) error {
	if db == nil {
		return nil
	}
	now = now.UTC()
	from := now.Add(-altsWindow)

	return db.Tx(ctx, func(tx *models.DB) error {
		sp, err := loadSales(ctx, tx, from, now)
		if err != nil {
			return err
		}
		given, income, err := loadFlows(ctx, tx, from, now, sp)
		if err != nil {
			return err
		}
		return replacePairFlags(ctx, tx, from, now, given, income)
	})
}

// loadSales reads the window's card sales once and derives what the run
// shares: each type's sale prices, and the median over all of them.
func loadSales(ctx context.Context, tx *models.DB, from, now time.Time) (*salePrices, error) {
	rows, err := ant.Raw[salePriceRow](tx, salesSQL, from, now).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("monitor: alt sale prices: %w", err)
	}
	sp := &salePrices{
		perType: make(map[string][]salePrice, len(rows)),
		medians: make(map[string]int64, len(rows)),
	}
	for _, r := range rows {
		sp.perType[r.Type] = append(sp.perType[r.Type], salePrice{ref: r.Ref, price: r.Price})
	}
	for t, ps := range sp.perType {
		sp.medians[t] = medianPrices(ps)
	}
	return sp, nil
}

// medianPrices is the interpolated middle price of a list of sales, as
// percentile_cont(0.5) would read it: the middle value, or the mean of the
// two middles for an even count.
func medianPrices(ps []salePrice) int64 {
	prices := make([]int64, 0, len(ps))
	for _, p := range ps {
		prices = append(prices, p.price)
	}
	return medianInt64(prices)
}

// medianInt64 is the interpolated middle of a list, sorted in place: the
// middle value, or the mean of the two middles for an even count.
func medianInt64(ps []int64) int64 {
	if len(ps) == 0 {
		return 0
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i] < ps[j] })
	m := len(ps) / 2
	if len(ps)%2 == 1 {
		return ps[m]
	}
	return int64(math.Round((float64(ps[m-1]) + float64(ps[m])) / 2))
}

// referenceValue is what the card in a sale being scored was worth: the
// median of the OTHER sales of the same type in the window — the sale's own
// ref is left out, so an inflated price cannot raise the yardstick it is
// measured against. With no other sales of the type, the rarity default
// stands in. A ref missing from the list leaves the full list, which is the
// set of sales the median was shaped by anyway.
func referenceValue(sales []salePrice, ref string, rarity int) int64 {
	others := make([]int64, 0, len(sales))
	for _, s := range sales {
		if s.ref != ref {
			others = append(others, s.price)
		}
	}
	if len(others) == 0 {
		return rarityDefault[rarity]
	}
	return medianInt64(others)
}

// loadFlows sums the value each ordered pair handed over and each giver's
// income over the window. Every component is aggregated in SQL; only the
// per-row results carry card values, applied in Go: cards moved in trades go
// through CardValue against the full median, while the sales being scored
// are valued against their leave-one-out reference.
func loadFlows(ctx context.Context, tx *models.DB, from, now time.Time, sp *salePrices) (map[pairKey]int64, map[string]int64, error) {
	given := make(map[pairKey]int64)
	add := func(giver, receiver string, v int64) {
		if v <= 0 {
			return
		}
		given[pairKey{giver, receiver}] += v
	}

	// Liens sent straight across in trades.
	liens, err := ant.Raw[flowRow](tx, tradeLiensSQL, from, now).All(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("monitor: trade liens: %w", err)
	}
	for _, r := range liens {
		add(r.Giver, r.Receiver, r.Value)
	}

	// Cards handed over in trades, at their recent value.
	cards, err := ant.Raw[cardRow](tx, tradeCardsSQL, from, now).All(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("monitor: trade cards: %w", err)
	}
	for _, r := range cards {
		add(r.Giver, r.Receiver, r.Cards*CardValue(ctx, tx, r.Type, r.Rarity, sp.medians))
	}

	// Market overpay: the buyer paid the seller more than the card's value
	// according to the type's other sales.
	sales, err := ant.Raw[saleRow](tx, marketOverpaySQL, from, now).All(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("monitor: market overpay: %w", err)
	}
	for _, r := range sales {
		add(r.Giver, r.Receiver, r.Price-referenceValue(sp.perType[r.Type], r.Ref, r.Rarity))
	}

	// Auction overpay: the winner paid the seller more than the card's value
	// according to the type's other sales.
	wins, err := ant.Raw[saleRow](tx, auctionOverpaySQL, from, now).All(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("monitor: auction overpay: %w", err)
	}
	for _, r := range wins {
		add(r.Giver, r.Receiver, r.Price-referenceValue(sp.perType[r.Type], r.Ref, r.Rarity))
	}

	// The givers' own income over the same window.
	incomeRows, err := ant.Raw[incomeRow](tx, giverIncomeSQL, from, now).All(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("monitor: giver income: %w", err)
	}
	income := make(map[string]int64, len(incomeRows))
	for _, r := range incomeRows {
		income[r.Giver] = r.Income
	}

	return given, income, nil
}

// replacePairFlags scores the stored pairs, reads their givers' signals and
// swaps the table over. The received value of a pair is the given value of
// the reverse pair over the same window.
func replacePairFlags(ctx context.Context, tx *models.DB, from, now time.Time, given map[pairKey]int64, income map[string]int64) error {
	type candidate struct {
		giver, receiver string
		given, received int64
	}

	var cands []candidate
	for k, g := range given {
		if g < MinFlow {
			continue
		}
		received := given[pairKey{k.receiver, k.giver}]
		// Score's oneWay is 0 exactly when nothing flowed one way; such a
		// pair is balanced by definition and not stored.
		if _, oneWay, _ := Score(PairSignals{Given: g, Received: received}); oneWay <= 0 {
			continue
		}
		cands = append(cands, candidate{giver: k.giver, receiver: k.receiver, given: g, received: received})
	}

	ids := make([]string, 0, len(cands))
	seen := make(map[string]struct{}, len(cands))
	for _, c := range cands {
		if _, ok := seen[c.giver]; ok {
			continue
		}
		seen[c.giver] = struct{}{}
		ids = append(ids, c.giver)
	}

	sigs, err := loadSignals(ctx, tx, from, now, ids)
	if err != nil {
		return err
	}

	flags := make([]*models.PairFlag, 0, len(cands))
	for _, c := range cands {
		sig := sigs[c.giver]
		s := PairSignals{
			Given:           c.given,
			Received:        c.received,
			GiverIncome:     income[c.giver],
			GiverAgeDays:    sig.ageDays,
			GiverLevel:      sig.level,
			GiverDaysActive: sig.daysActive,
		}
		score, oneWay, share := Score(s)
		flags = append(flags, &models.PairFlag{
			GiverID:         c.giver,
			ReceiverID:      c.receiver,
			Score:           score,
			GivenValue:      c.given,
			ReceivedValue:   c.received,
			OneWay:          oneWay,
			IncomeShare:     share,
			GiverAgeDays:    sig.ageDays,
			GiverLevel:      sig.level,
			GiverDaysActive: sig.daysActive,
			ComputedAt:      now,
		})
	}

	if _, err := ant.Raw[any](tx, `DELETE FROM pair_flags`).Exec(ctx); err != nil {
		return fmt.Errorf("monitor: clear pair_flags: %w", err)
	}
	if len(flags) == 0 {
		return nil
	}
	if err := tx.PairFlags.Insert(ctx, flags...); err != nil {
		return fmt.Errorf("monitor: store pair_flags: %w", err)
	}
	return nil
}

// loadSignals reads the weakness signals of the given givers; a giver with
// no players row ages from their first event instead.
func loadSignals(ctx context.Context, tx *models.DB, from, now time.Time, givers []string) (map[string]giverSignals, error) {
	out := make(map[string]giverSignals, len(givers))
	if len(givers) == 0 {
		return out, nil
	}

	rows, err := ant.Raw[giverSignalsRow](tx, giverSignalsSQL,
		givers, from.Format(time.DateOnly), now.Format(time.DateOnly),
	).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("monitor: giver signals: %w", err)
	}
	for _, r := range rows {
		var age int
		if r.Created != nil {
			age = int(now.Sub(*r.Created) / (24 * time.Hour))
			if age < 0 {
				age = 0
			}
		}
		out[r.Giver] = giverSignals{ageDays: age, level: r.Level, daysActive: int(r.Days)}
	}
	return out, nil
}

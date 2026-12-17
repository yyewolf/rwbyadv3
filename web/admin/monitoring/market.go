package monitoring

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/web/api"
)

// salesPoint is one day's market sales: how many sales went through and
// what they sold for, each sale counted once across its two event rows.
type salesPoint struct {
	Day    string  `json:"day"`
	Count  float64 `json:"count"`
	Volume float64 `json:"volume"`
}

// medianPrice is one card type's sales over the range, with the interpolated
// middle price the medians read, most volume first.
type medianPrice struct {
	CardType string `json:"cardType"`
	Name     string `json:"name"`
	Sales    int64  `json:"sales"`
	Volume   int64  `json:"volume"`
	Median   int64  `json:"median"`
}

// openMarket is what the market is holding right now: the listings for
// sale and the auctions still running.
type openMarket struct {
	Listings int64 `json:"listings"`
	Auctions int64 `json:"auctions"`
}

// marketOutput is the market page's data over the asked range.
type marketOutput struct {
	Sales   []salesPoint  `json:"sales"`
	Medians []medianPrice `json:"medians"`
	Open    openMarket    `json:"open"`
}

// salesSQL reads the range's card sales, one row per sale ref: a
// listing.sold ref taken once (both of its sides' rows carry the same
// price and type) and an auction.won ref with the type joined from the
// card.moved row written under the same auction ref, which the win's data
// lacks. The medians per type come from these prices.
const salesSQL = `
WITH sold AS (
    SELECT DISTINCT ON (ref_id) ref_id AS ref, data->>'card_type' AS type,
           (data->>'price')::bigint AS price
    FROM events
    WHERE kind = 'listing.sold' AND ref_id IS NOT NULL
      AND data->>'card_type' IS NOT NULL AND data->>'price' IS NOT NULL
      AND at >= $1 AND at < $2
    ORDER BY ref_id
),
won AS (
    SELECT w.ref_id AS ref, m.data->>'type' AS type, (w.data->>'price')::bigint AS price
    FROM events w
    JOIN events m ON m.kind = 'card.moved' AND m.data->>'how' = 'auction'
                 AND m.ref_id = w.ref_id AND m.at >= $1 AND m.at < $2
                 AND m.data->>'type' IS NOT NULL
    WHERE w.kind = 'auction.won' AND w.data->>'price' IS NOT NULL
      AND w.at >= $1 AND w.at < $2
)
SELECT ref, type, price FROM sold
UNION ALL
SELECT ref, type, price FROM won`

// saleRow scans one sale's ref, type and price.
type saleRow struct {
	Ref   string
	Type  string
	Price int64
}

// market reads the range's sales per day from the daily rollups, the
// median price per card type from the sales themselves, and what the
// market holds right now from its tables.
func (h *Handler) market(ctx context.Context, in *rangeInput) (*api.Output[marketOutput], error) {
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

	out := &marketOutput{
		Sales: make([]salesPoint, 0, len(ordered)),
	}
	for _, day := range ordered {
		stats := days[day.Format(time.DateOnly)]
		out.Sales = append(out.Sales, salesPoint{
			Day:    day.Format(time.DateOnly),
			Count:  stats[statKey{"market.sales", ""}],
			Volume: stats[statKey{"market.volume", ""}],
		})
	}

	out.Medians, err = h.marketMedians(ctx, start, time.Now())
	if err != nil {
		return nil, err
	}

	if out.Open.Listings, err = h.deps.DB.Listings.Count(ctx); err != nil {
		return nil, handleErr("could not count the listings", err)
	}
	if out.Open.Auctions, err = h.deps.DB.Auctions.
		Where(ant.Gt(&models.Auctions.EndsAt, time.Now())).
		Count(ctx); err != nil {
		return nil, handleErr("could not count the auctions", err)
	}

	return api.OK(*out), nil
}

// marketMedians reads the range's sales and answers, per card type, how
// many sold, for what in total, and the median price — the top 20 by
// volume, named from the card types.
func (h *Handler) marketMedians(ctx context.Context, from, to time.Time) ([]medianPrice, error) {
	rows, err := ant.Raw[saleRow](h.deps.DB, salesSQL, from, to).All(ctx)
	if err != nil {
		return nil, handleErr("could not read the sales", err)
	}

	type prices struct {
		sales  int64
		volume int64
		list   []int64
	}
	perType := map[string]*prices{}
	for _, r := range rows {
		p := perType[r.Type]
		if p == nil {
			p = &prices{}
			perType[r.Type] = p
		}
		p.sales++
		p.volume += r.Price
		p.list = append(p.list, r.Price)
	}

	out := make([]medianPrice, 0, len(perType))
	for cardType, p := range perType {
		out = append(out, medianPrice{
			CardType: cardType,
			Sales:    p.sales,
			Volume:   p.volume,
			Median:   medianInt64(p.list),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Volume != out[j].Volume {
			return out[i].Volume > out[j].Volume
		}
		return out[i].CardType < out[j].CardType
	})
	if len(out) > 20 {
		out = out[:20]
	}

	// The names sit in the card types: one lookup per listed type, at most
	// twenty.
	for i := range out {
		name, err := h.cardTypeName(ctx, out[i].CardType)
		if err != nil {
			return nil, err
		}
		out[i].Name = name
	}
	return out, nil
}

// loadMedians is each card type's median sale price over the window, what
// the player drill-down values its top cards against, and the alt score's
// own valuation approach: the listing sales taken once per ref and the
// auction wins with their type joined from the card move.
func loadMedians(ctx context.Context, db *models.DB, from, to time.Time) (map[string]int64, error) {
	rows, err := ant.Raw[saleRow](db, salesSQL, from, to).All(ctx)
	if err != nil {
		return nil, err
	}
	perType := map[string][]int64{}
	for _, r := range rows {
		perType[r.Type] = append(perType[r.Type], r.Price)
	}
	medians := make(map[string]int64, len(perType))
	for cardType, prices := range perType {
		medians[cardType] = medianInt64(prices)
	}
	return medians, nil
}

// cardTypeName resolves a card type's display name, the id itself when the
// type has no row.
func (h *Handler) cardTypeName(ctx context.Context, cardType string) (string, error) {
	t, err := h.deps.DB.CardTypes.Where(ant.Eq(&models.CardTypes.ID, cardType)).First(ctx)
	if models.IsNotFound(err) {
		return cardType, nil
	}
	if err != nil {
		return "", handleErr("could not read the card type", err)
	}
	return t.Name, nil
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

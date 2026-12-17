package monitoring

import (
	"context"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/web/api"
)

// altPair is one flagged giver → receiver pair of the nightly alt score,
// with both players' usernames beside the ids. The pair_flags table is
// replaced each night, so the rows carry their own computed-at.
type altPair struct {
	GiverID         string    `json:"giverId"`
	GiverName       string    `json:"giverName"`
	ReceiverID      string    `json:"receiverId"`
	ReceiverName    string    `json:"receiverName"`
	Score           float64   `json:"score"`
	GivenValue      int64     `json:"givenValue"`
	ReceivedValue   int64     `json:"receivedValue"`
	OneWay          float64   `json:"oneWay"`
	IncomeShare     float64   `json:"incomeShare"`
	GiverAgeDays    int       `json:"giverAgeDays"`
	GiverLevel      int64     `json:"giverLevel"`
	GiverDaysActive int       `json:"giverDaysActive"`
	ComputedAt      time.Time `json:"computedAt"`
}

// altPairRow scans one pair_flags row with the two usernames joined on.
type altPairRow struct {
	GiverID         string
	GiverName       string
	ReceiverID      string
	ReceiverName    string
	Score           float64
	GivenValue      int64
	ReceivedValue   int64
	OneWay          float64
	IncomeShare     float64
	GiverAgeDays    int64
	GiverLevel      int64
	GiverDaysActive int64
	ComputedAt      time.Time
}

// altsPage is the alt farming page's list, highest score first.
type altsPage struct {
	Items []altPair `json:"items"`
}

// altsSQL reads the pair flags with the two usernames joined on, highest
// score first.
const altsSQL = `
SELECT f.giver_id, COALESCE(g.username, '') AS giver_name,
       f.receiver_id, COALESCE(r.username, '') AS receiver_name,
       f.score, f.given_value, f.received_value, f.one_way, f.income_share,
       f.giver_age_days, f.giver_level, f.giver_days_active, f.computed_at
FROM pair_flags f
LEFT JOIN players g ON g.id = f.giver_id
LEFT JOIN players r ON r.id = f.receiver_id
ORDER BY f.score DESC`

// alts reads the pair flags as the nightly job left them, with the players'
// usernames joined on so the page never has to resolve an id itself.
func (h *Handler) alts(ctx context.Context, _ *struct{}) (*api.Output[altsPage], error) {
	rows, err := ant.Raw[altPairRow](h.deps.DB, altsSQL).All(ctx)
	if err != nil {
		return nil, handleErr("could not read the pair flags", err)
	}

	items := make([]altPair, 0, len(rows))
	for _, r := range rows {
		items = append(items, altPair{
			GiverID:         r.GiverID,
			GiverName:       r.GiverName,
			ReceiverID:      r.ReceiverID,
			ReceiverName:    r.ReceiverName,
			Score:           r.Score,
			GivenValue:      r.GivenValue,
			ReceivedValue:   r.ReceivedValue,
			OneWay:          r.OneWay,
			IncomeShare:     r.IncomeShare,
			GiverAgeDays:    int(r.GiverAgeDays),
			GiverLevel:      r.GiverLevel,
			GiverDaysActive: int(r.GiverDaysActive),
			ComputedAt:      r.ComputedAt,
		})
	}
	return api.OK(altsPage{Items: items}), nil
}

package monitoring

import (
	"context"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/web/api"
)

// rarityDay is one day's cards created of one rarity, the rarity as the
// ledger wrote it.
type rarityDay struct {
	Day    string  `json:"day"`
	Rarity string  `json:"rarity"`
	Count  float64 `json:"count"`
}

// boxDay is one day's boxes opened of one box type.
type boxDay struct {
	Day     string  `json:"day"`
	BoxType string  `json:"boxType"`
	Count   float64 `json:"count"`
}

// upgradeStats is the upgrade minigame over the range: the liens the
// sessions spent, the sessions the players banked (the card kept the EV)
// and the ones they missed (the EV was lost).
type upgradeStats struct {
	Spent  int64 `json:"spent"`
	Banks  int64 `json:"banks"`
	Misses int64 `json:"misses"`
}

// cardsOutput is the cards page's data over the asked range, today
// included live.
type cardsOutput struct {
	Created []rarityDay   `json:"created"`
	Alive   []rarityCount `json:"alive"`
	Boxes   []boxDay      `json:"boxes"`
	Upgrade upgradeStats  `json:"upgrade"`
}

// cards reads the range's card creation per rarity, the boxes opened per
// type and the upgrade spend from the daily rollups, the alive cards from
// today's snapshot, and the upgrade banks versus misses from the
// card.upgraded events, which the rollups do not break down.
func (h *Handler) cards(ctx context.Context, in *rangeInput) (*api.Output[cardsOutput], error) {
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

	out := &cardsOutput{
		Created: make([]rarityDay, 0),
		Boxes:   make([]boxDay, 0),
	}

	for _, day := range ordered {
		stats := days[day.Format(time.DateOnly)]
		dayKey := day.Format(time.DateOnly)

		for k, v := range stats {
			switch k.metric {
			case "cards.created":
				out.Created = append(out.Created, rarityDay{Day: dayKey, Rarity: k.dimension, Count: v})
			case "boxes.opened":
				out.Boxes = append(out.Boxes, boxDay{Day: dayKey, BoxType: k.dimension, Count: v})
			case "upgrade.spent":
				out.Upgrade.Spent += int64(v)
			}
		}
	}

	// The alive cards are a snapshot, not a series: today's live one.
	todayStats := days[time.Now().UTC().Truncate(24*time.Hour).Format(time.DateOnly)]
	out.Alive = make([]rarityCount, 0)
	for k, v := range todayStats {
		if k.metric == "cards.alive" {
			out.Alive = append(out.Alive, rarityCount{Rarity: k.dimension, Count: int64(v)})
		}
	}

	out.Upgrade.Banks, out.Upgrade.Misses, err = h.upgradeOutcomes(ctx, start)
	if err != nil {
		return nil, err
	}

	return api.OK(*out), nil
}

// upgradeOutcomesSQL reads the range's card.upgraded events once: a session
// the player banked moved the card's EV, a miss ended where it started.
const upgradeOutcomesSQL = `
SELECT COALESCE(SUM(CASE WHEN data->>'ev_before' = data->>'ev_after' THEN 1 ELSE 0 END), 0)::bigint AS misses,
       COALESCE(SUM(CASE WHEN data->>'ev_before' <> data->>'ev_after' THEN 1 ELSE 0 END), 0)::bigint AS banks
FROM events
WHERE kind = 'card.upgraded' AND at >= $1 AND at < $2`

// upgradeOutcomes counts the range's banked and missed upgrade sessions.
func (h *Handler) upgradeOutcomes(ctx context.Context, start time.Time) (banks, misses int64, err error) {
	row, err := ant.Raw[struct {
		Misses int64
		Banks  int64
	}](h.deps.DB, upgradeOutcomesSQL, start, time.Now()).First(ctx)
	if err != nil {
		return 0, 0, handleErr("could not read the upgrade outcomes", err)
	}
	return row.Banks, row.Misses, nil
}

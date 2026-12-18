package models

import (
	"time"
	"uuid"

	"github.com/skudra-go/ant"
)

// Event is one append-only record of something important that happened, such
// as a change to a player's liens or a card that moved. The ledger writes it
// in the same transaction as the change it describes; nothing ever updates
// or deletes a row.
type Event struct {
	ID uuid.UUID

	// At is when it happened: the ledger sets now(), not the database.
	At time.Time

	Kind string

	// Source is the feature the event came from: daily, mission, dungeon,
	// arena, pve, duel, levelup, shop, trade, market, auction, upgrade,
	// veteran, admin, preprod, lootbox, release…
	Source string

	PlayerID string

	// OtherPlayerID is the counterparty of a trade, a sale, an auction or an
	// admin action; nil when there is none.
	OtherPlayerID *string
	CardID        *uuid.UUID

	LiensDelta int64 // 0 when none
	DustDelta  int64 // 0 when none

	// RefID is the id of the trade, listing, dungeon run or whatever the
	// event came from.
	RefID *string

	// Data holds the details: card type, rarity, IV, price, box contents…
	Data map[string]any
}

func (Event) Configure(b *ant.ModelBuilder[Event]) {
	b.Table("events")
	b.NoTimestamps()
	ant.GenerateKey(b, &Events.ID, uuid.New)
	b.Column(&Events.Data).Type("jsonb")

	b.Index(&Events.At)
	b.Index(&Events.PlayerID).And(&Events.At)
	// Most rows have no counterparty, no card and no ref, so those indexes
	// leave the nulls out.
	b.Index(&Events.OtherPlayerID).And(&Events.At).Where("other_player_id IS NOT NULL")
	b.Index(&Events.Kind).And(&Events.At)
	b.Index(&Events.CardID).Where("card_id IS NOT NULL")
	b.Index(&Events.RefID).Where("ref_id IS NOT NULL")
}

// UsageCount counts one thing used on one day: a command (the full
// interaction path) or an activity launch. One row per (day, kind, name),
// upserted: counts only, to keep the day's volume out of the timeline.
type UsageCount struct {
	Day   time.Time
	Kind  string
	Name  string
	Count int64
}

func (UsageCount) Configure(b *ant.ModelBuilder[UsageCount]) {
	b.Table("usage_counts")
	b.NoTimestamps()
	b.Column(&UsageCounts.Day).Type("date")
	b.CompositeKey(ant.F(&UsageCounts.Day), ant.F(&UsageCounts.Kind), ant.F(&UsageCounts.Name))
}

// PlayerDay marks that a player did anything on a day, an interaction or an
// Activity API call alike: one row per (day, player), inserted with ON
// CONFLICT DO NOTHING. It defines players.active and the alt score's days
// active, so a player who only browses still counts.
type PlayerDay struct {
	Day      time.Time
	PlayerID string
}

func (PlayerDay) Configure(b *ant.ModelBuilder[PlayerDay]) {
	b.Table("player_days")
	b.NoTimestamps()
	b.Column(&PlayerDays.Day).Type("date")
	b.CompositeKey(ant.F(&PlayerDays.Day), ant.F(&PlayerDays.PlayerID))
}

// ErrorLog is one warn or error slog record, kept so the health page can
// show what went wrong. A buffered handler writes it, and a nightly prune
// caps the table at its last 10,000 rows.
type ErrorLog struct {
	ID      uuid.UUID
	At      time.Time
	Level   string
	Message string
	Attrs   map[string]any
}

func (ErrorLog) Configure(b *ant.ModelBuilder[ErrorLog]) {
	b.Table("error_logs")
	b.NoTimestamps()
	ant.GenerateKey(b, &ErrorLogs.ID, uuid.New)
	b.Column(&ErrorLogs.Attrs).Type("jsonb")
	b.Index(&ErrorLogs.At)
}

// DailyStat is one metric of one day, one row per (day, metric, dimension):
// money supply, faucets and sinks by source, balance percentiles. The
// nightly rollup replaces each day's rows, and the dashboard computes today
// live from events, so it is never a day behind.
type DailyStat struct {
	Day    time.Time
	Metric string

	// Dimension breaks a metric down, such as the source of a flow or a
	// rarity; "" when the metric has none.
	Dimension string

	Value float64
}

func (DailyStat) Configure(b *ant.ModelBuilder[DailyStat]) {
	b.Table("daily_stats")
	b.NoTimestamps()
	b.Column(&DailyStats.Day).Type("date")
	b.CompositeKey(ant.F(&DailyStats.Day), ant.F(&DailyStats.Metric), ant.F(&DailyStats.Dimension))
}

// PairFlag scores one ordered pair of players (giver → receiver) over the
// rolling 30-day window, for the alt-farming page to rank: how much value
// flowed one way, how much came back, and the giver's weakness signals. The
// nightly job replaces the rows each run.
type PairFlag struct {
	GiverID    string
	ReceiverID string

	Score         float64
	GivenValue    int64
	ReceivedValue int64
	OneWay        float64 // (given − received) / given
	IncomeShare   float64 // the giver's share of their own income sent here

	GiverAgeDays    int
	GiverLevel      int64
	GiverDaysActive int

	ComputedAt time.Time
}

func (PairFlag) Configure(b *ant.ModelBuilder[PairFlag]) {
	b.Table("pair_flags")
	b.NoTimestamps()
	b.CompositeKey(ant.F(&PairFlags.GiverID), ant.F(&PairFlags.ReceiverID))
}

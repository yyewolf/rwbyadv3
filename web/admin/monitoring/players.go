package monitoring

import (
	"context"
	"log/slog"
	"sort"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
	"github.com/yyewolf/rwbyadv3/web/api"
)

// playerSummary is one row of the player list.
type playerSummary struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	Level     int64     `json:"level"`
	Liens     int64     `json:"liens"`
	Escrow    int64     `json:"escrow"`
	Dust      int64     `json:"dust"`
	Cards     int64     `json:"cards"`
	CreatedAt time.Time `json:"createdAt"`
}

// playersInput is one page of the player list, by name or id.
type playersInput struct {
	Query  string `query:"q" doc:"Username or id to look for"`
	Cursor string `query:"cursor" doc:"The previous page's nextCursor"`
	Limit  int    `query:"limit" doc:"Page size, 1 to 200, 50 by default"`
}

// playersPage is one page of players, newest first.
type playersPage struct {
	Items      []playerSummary `json:"items"`
	NextCursor string          `json:"nextCursor"`
}

// playersListRow scans one row of the player list query.
type playersListRow struct {
	ID        string
	Username  string
	Level     int64
	Liens     int64
	Escrow    int64
	Dust      int64
	Cards     int64
	CreatedAt time.Time
}

// playersListSQL is one page of players with their card counts, the keyset
// predicate of the cursor applied before the grouping.
const playersListSQL = `
SELECT p.id, p.username, p.level, p.liens, p.liens_in_auction AS escrow,
       p.gold_stars AS dust, COUNT(c.id)::bigint AS cards, p.created_at
FROM players p
LEFT JOIN cards c ON c.player_id = p.id
WHERE ($1::text = '' OR p.username ILIKE $1 OR p.id ILIKE $1)
  AND ($2::timestamptz IS NULL OR (p.created_at, p.id) < ($2::timestamptz, $3::text))
GROUP BY p.id
ORDER BY p.created_at DESC, p.id DESC
LIMIT $4`

// players answers one page of the player list, the same at|id cursor walk
// the events list uses.
func (h *Handler) players(ctx context.Context, in *playersInput) (*api.Output[playersPage], error) {
	limit := clampLimit(in.Limit)

	var cursorAt *time.Time
	var cursorID string
	if in.Cursor != "" {
		at, id, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, api.BadRequest("cursor is not valid.")
		}
		cursorAt = &at
		cursorID = id
	}

	// The search matches a substring of the name or the id, with the LIKE
	// wildcards in the query escaped first.
	pattern := ""
	if in.Query != "" {
		pattern = "%" + likePattern(in.Query) + "%"
	}
	rows, err := ant.Raw[playersListRow](h.deps.DB, playersListSQL,
		pattern, cursorAt, cursorID, limit+1,
	).All(ctx)
	if err != nil {
		return nil, handleErr("could not read the players", err)
	}

	page := playersPage{Items: make([]playerSummary, 0, len(rows))}
	for _, r := range first(rows, limit) {
		page.Items = append(page.Items, playerSummary{
			ID:        r.ID,
			Username:  r.Username,
			Level:     r.Level,
			Liens:     r.Liens,
			Escrow:    r.Escrow,
			Dust:      r.Dust,
			Cards:     r.Cards,
			CreatedAt: r.CreatedAt,
		})
	}
	if len(rows) > limit {
		last := rows[limit-1]
		page.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return api.OK(page), nil
}

// playerBalances are the player's three balances as the players row reads
// them right now.
type playerBalances struct {
	Liens  int64 `json:"liens"`
	Escrow int64 `json:"escrow"`
	Dust   int64 `json:"dust"`
}

// playerRecon is the reconciliation of one player: the sum of their ledger
// deltas against their balances. A drift means a money path bypassed the
// ledger for them.
type playerRecon struct {
	Ok         bool  `json:"ok"`
	LiensSum   int64 `json:"liensSum"`
	DustSum    int64 `json:"dustSum"`
	LiensDrift int64 `json:"liensDrift"`
	DustDrift  int64 `json:"dustDrift"`
}

// playerProfile is the players row plus when their ledger starts.
type playerProfile struct {
	ID        string     `json:"id"`
	Username  string     `json:"username"`
	Level     int64      `json:"level"`
	CreatedAt time.Time  `json:"createdAt"`
	JoinedAt  *time.Time `json:"joinedAt"`
}

// rarityCount is one rarity's card count, the rarity as the ledger writes
// it, so a rarity the data misses never fails the read.
type rarityCount struct {
	Rarity string `json:"rarity"`
	Count  int64  `json:"count"`
}

// cardTop is one of the player's most valuable cards.
type cardTop struct {
	ID       string  `json:"id"`
	CardType string  `json:"cardType"`
	Name     string  `json:"name"`
	Rarity   int     `json:"rarity"`
	Level    int64   `json:"level"`
	IV       float64 `json:"iv"`
	Value    int64   `json:"value"`
}

// playerCards is the card section: the counts by rarity and the top cards
// by value.
type playerCards struct {
	CountByRarity []rarityCount `json:"countByRarity"`
	Top           []cardTop     `json:"top"`
}

// tradeItem is one trade the player took part in, either side.
type tradeItem struct {
	ID           string    `json:"id"`
	InitiatorID  string    `json:"initiatorId"`
	ReceiverID   string    `json:"receiverId"`
	Status       string    `json:"status"`
	OfferLiens   int64     `json:"offerLiens"`
	ReceiveLiens int64     `json:"receiveLiens"`
	OfferCards   []string  `json:"offerCards"`
	ReceiveCards []string  `json:"receiveCards"`
	CreatedAt    time.Time `json:"createdAt"`
}

// badgeItem is one badge the player holds, named from the registry.
type badgeItem struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Emoji    string    `json:"emoji"`
	EarnedAt time.Time `json:"earnedAt"`
}

// counterparty is one player the player traded with, paid or was paid by,
// most events first.
type counterparty struct {
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	Count    int64  `json:"count"`
}

// playerDetail is the player drill-down's data.
type playerDetail struct {
	Profile        playerProfile  `json:"profile"`
	Balances       playerBalances `json:"balances"`
	Recon          playerRecon    `json:"recon"`
	Events         []eventItem    `json:"events"`
	Cards          playerCards    `json:"cards"`
	Trades         []tradeItem    `json:"trades"`
	Badges         []badgeItem    `json:"badges"`
	Counterparties []counterparty `json:"counterparties"`
}

// playerInput names the player the drill-down is about.
type playerInput struct {
	PlayerID string `path:"playerId" doc:"The player's Discord id"`
}

// player answers the drill-down for one player: who they are, what they
// hold, whether their ledger adds up, and what they have been doing.
func (h *Handler) player(ctx context.Context, in *playerInput) (*api.Output[playerDetail], error) {
	p, err := h.deps.DB.Players.Where(ant.Eq(&models.Players.ID, in.PlayerID)).Single(ctx)
	if models.IsNotFound(err) {
		return nil, api.NotFound("No such player.")
	}
	if err != nil {
		return nil, handleErr("could not read the player", err)
	}

	out := &playerDetail{}
	out.Profile = playerProfile{
		ID:        p.ID,
		Username:  p.Username,
		Level:     p.Level,
		CreatedAt: p.CreatedAt,
		JoinedAt:  h.firstEventAt(ctx, p.ID),
	}
	out.Balances = playerBalances{
		Liens:  p.Liens,
		Escrow: p.LiensInAuction,
		Dust:   p.GoldStars,
	}
	out.Recon, err = h.recon(ctx, p)
	if err != nil {
		return nil, err
	}

	events, err := h.deps.DB.Events.
		Where(ant.Eq(&models.Events.PlayerID, p.ID)).
		OrderByDesc(&models.Events.At).
		ThenByDesc(&models.Events.ID).
		Limit(50).
		All(ctx)
	if err != nil {
		return nil, handleErr("could not read the player's events", err)
	}
	out.Events = eventItems(events)

	out.Cards, err = h.playerCards(ctx, p.ID)
	if err != nil {
		return nil, err
	}

	trades, err := h.deps.DB.Trades.
		Where(ant.Or(
			ant.Eq(&models.Trades.InitiatorID, p.ID),
			ant.Eq(&models.Trades.ReceiverID, p.ID),
		)).
		OrderByDesc(&models.Trades.CreatedAt).
		Limit(20).
		All(ctx)
	if err != nil {
		return nil, handleErr("could not read the player's trades", err)
	}
	out.Trades = make([]tradeItem, 0, len(trades))
	for _, t := range trades {
		out.Trades = append(out.Trades, tradeItem{
			ID:           t.ID.String(),
			InitiatorID:  t.InitiatorID,
			ReceiverID:   t.ReceiverID,
			Status:       string(t.Status),
			OfferLiens:   t.OfferLiens,
			ReceiveLiens: t.ReceiveLiens,
			OfferCards:   nonNilStrings(t.OfferCards),
			ReceiveCards: nonNilStrings(t.ReceiveCards),
			CreatedAt:    t.CreatedAt,
		})
	}

	badgeRows, err := h.deps.DB.PlayerBadges.
		Where(ant.Eq(&models.PlayerBadges.PlayerID, p.ID)).
		OrderBy(&models.PlayerBadges.EarnedAt).
		All(ctx)
	if err != nil {
		return nil, handleErr("could not read the player's badges", err)
	}
	out.Badges = make([]badgeItem, 0, len(badgeRows))
	for _, b := range badgeRows {
		badge, ok := badges.Get(b.BadgeID)
		if !ok {
			// A badge the registry no longer names keeps its id only.
			badge.Name = b.BadgeID
		}
		out.Badges = append(out.Badges, badgeItem{
			ID:       b.BadgeID,
			Name:     badge.Name,
			Emoji:    badge.Emoji,
			EarnedAt: b.EarnedAt,
		})
	}

	counterparties, err := h.counterparties(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	out.Counterparties = counterparties

	return api.OK(*out), nil
}

// firstEventAt is when the player's ledger starts, nil with no events. A
// read failure is the same: the garnish never fails the drill-down.
func (h *Handler) firstEventAt(ctx context.Context, playerID string) *time.Time {
	row, err := ant.Raw[struct{ At *time.Time }](h.deps.DB,
		`SELECT MIN(at) AS at FROM events WHERE player_id = $1`, playerID,
	).First(ctx)
	if err != nil {
		if !models.IsNotFound(err) {
			slog.Error("monitoring: could not read the player's first event", "err", err)
		}
		return nil
	}
	return row.At
}

// reconRow scans one player's ledger sums.
type reconRow struct {
	LiensSum int64
	DustSum  int64
}

// recon compares the player's event sums to their balances: ok when they
// agree, and the drift — balance minus sum — when they do not. A read
// failure is an error, never a fake drift: a sentinel could read as a real
// bypassed ledger.
func (h *Handler) recon(ctx context.Context, p *models.Player) (playerRecon, error) {
	row, err := ant.Raw[reconRow](h.deps.DB,
		`SELECT COALESCE(SUM(liens_delta), 0)::bigint AS liens_sum,
		        COALESCE(SUM(dust_delta), 0)::bigint AS dust_sum
		 FROM events WHERE player_id = $1`, p.ID,
	).First(ctx)
	if err != nil {
		return playerRecon{}, handleErr("could not read the player's reconciliation", err)
	}

	recon := playerRecon{
		LiensSum: row.LiensSum,
		DustSum:  row.DustSum,
	}
	recon.LiensDrift = (p.Liens + p.LiensInAuction) - row.LiensSum
	recon.DustDrift = p.GoldStars - row.DustSum
	recon.Ok = recon.LiensDrift == 0 && recon.DustDrift == 0
	return recon, nil
}

// cardsByRarityRow scans one rarity's count for one player.
type cardsByRarityRow struct {
	Rarity string
	Count  int64
}

// playerCards counts the player's cards by rarity and ranks the top 20 by
// value: the type's recent median sale price, or its rarity default when it
// has not sold — the same valuation the alt score uses.
func (h *Handler) playerCards(ctx context.Context, playerID string) (playerCards, error) {
	out := playerCards{
		CountByRarity: make([]rarityCount, 0),
		Top:           make([]cardTop, 0),
	}

	rows, err := ant.Raw[cardsByRarityRow](h.deps.DB,
		`SELECT rarity::text AS rarity, COUNT(*)::bigint AS count
		 FROM cards WHERE player_id = $1 GROUP BY rarity ORDER BY rarity`, playerID,
	).All(ctx)
	if err != nil {
		return out, handleErr("could not count the player's cards", err)
	}
	for _, r := range rows {
		out.CountByRarity = append(out.CountByRarity, rarityCount{Rarity: r.Rarity, Count: r.Count})
	}

	cards, err := h.deps.DB.Cards.
		Where(ant.Eq(&models.Cards.PlayerID, playerID)).
		IncludeOne(&models.Cards.Type).
		All(ctx)
	if err != nil {
		return out, handleErr("could not read the player's cards", err)
	}

	medians, err := loadMedians(ctx, h.deps.DB, time.Now().UTC().Add(-30*24*time.Hour), time.Now())
	if err != nil {
		return out, handleErr("could not read the card prices", err)
	}

	top := make([]cardTop, 0, len(cards))
	for _, c := range cards {
		item := cardTop{
			ID:       c.ID.String(),
			CardType: c.CardType,
			Rarity:   c.Rarity,
			Level:    c.Level,
			IV:       c.IndividualValue,
		}
		if c.Type != nil {
			item.Name = c.Type.Name
		}
		item.Value = monitor.CardValue(ctx, h.deps.DB, c.CardType, c.Rarity, medians)
		top = append(top, item)
	}
	sort.Slice(top, func(i, j int) bool { return top[i].Value > top[j].Value })
	if len(top) > 20 {
		top = top[:20]
	}
	out.Top = top
	return out, nil
}

// counterpartyRow scans one counterparty's event count.
type counterpartyRow struct {
	PlayerID string
	Name     string
	Count    int64
}

// counterpartiesSQL counts whom the player's events name, most first.
const counterpartiesSQL = `
SELECT e.other_player_id AS player_id, COALESCE(p.username, '') AS name,
       COUNT(*)::bigint AS count
FROM events e
LEFT JOIN players p ON p.id = e.other_player_id
WHERE e.player_id = $1 AND e.other_player_id IS NOT NULL
GROUP BY 1, 2
ORDER BY count DESC
LIMIT 10`

// counterparties reads the top 10 counterparties by event count.
func (h *Handler) counterparties(ctx context.Context, playerID string) ([]counterparty, error) {
	rows, err := ant.Raw[counterpartyRow](h.deps.DB, counterpartiesSQL, playerID).All(ctx)
	if err != nil {
		return nil, handleErr("could not read the player's counterparties", err)
	}
	out := make([]counterparty, 0, len(rows))
	for _, r := range rows {
		out = append(out, counterparty{PlayerID: r.PlayerID, Name: r.Name, Count: r.Count})
	}
	return out, nil
}

// nonNilStrings answers an empty list for a nil one, so the JSON never
// carries a null array.
func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

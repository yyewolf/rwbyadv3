// Package privacy answers the two requests the privacy page promises: a copy
// of everything the game stores about one person, and its deletion. The
// owner runs both with cmd/privacy; no bot command or web route reaches it.
package privacy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// store is one table that holds personal data, and which of its rows are
// about the person $1. The list is in deletion order: rows that point at a
// card or a player go before it. A new table belongs here or in the test's
// list of tables without personal data.
type store struct {
	table string
	mine  string
	// secret columns never leave in an export: they log a person in.
	secret []string
	// internal tables are erased but not exported: they repeat what the
	// other tables hold.
	internal bool
}

// mentions matches a row that names the person anywhere, for tables that
// keep ids inside free form json or text.
const mentions = `t::text LIKE '%' || $1 || '%'`

var stores = []store{
	{table: "auction_bids", mine: "player_id = $1"},
	{table: "auctions", mine: "player_id = $1"},
	{table: "listings", mine: "player_id = $1"},
	{table: "trades", mine: "initiator_id = $1 OR receiver_id = $1"},
	{table: "duels", mine: "challenger_id = $1 OR opponent_id = $1"},
	{table: "pve_fights", mine: "player_id = $1"},
	{table: "dungeons", mine: "player_id = $1"},
	{table: "expeditions", mine: "player_id = $1"},
	{table: "card_upgrade_sessions", mine: "player_id = $1"},
	{table: "loot_boxes", mine: "player_id = $1"},
	{table: "player_card_favorites", mine: "player_id = $1"},
	{table: "player_badges", mine: "player_id = $1"},
	{table: "hunt_votes", mine: "player_id = $1"},
	{table: "player_limits", mine: "player_id = $1"},
	{table: "player_settings", mine: "player_id = $1"},
	{table: "player_days", mine: "player_id = $1"},
	{table: "dailies", mine: "player_id = $1"},
	{table: "github_stars", mine: "player_id = $1"},
	{table: "cookies", mine: "player_id = $1", secret: []string{"id"}},
	{table: "auth_states", mine: "player_id = $1", secret: []string{"id"}},
	{table: "activity_launches", mine: "player_id = $1"},
	{table: "pair_flags", mine: "giver_id = $1 OR receiver_id = $1"},
	{table: "events", mine: "player_id = $1"},
	{table: "veterans", mine: "discord_id = $1"},
	{table: "error_logs", mine: mentions},
	// A job that is running holds its row; the sweep below catches it.
	{table: "river_job", mine: "state <> 'running' AND " + mentions, internal: true},
	{table: "cards", mine: "player_id = $1"},
	{table: "players", mine: "id = $1"},
}

// busy is what must end before a person can be erased: each holds another
// player's liens or a fight the bot is still writing to. All of them end by
// themselves.
var busy = []struct{ what, query string }{
	{"open auctions", `SELECT count(*) FROM auctions WHERE player_id = $1`},
	{"bids on open auctions", `SELECT count(*) FROM auction_bids WHERE player_id = $1`},
	{"unfinished duels", `SELECT count(*) FROM duels WHERE (challenger_id = $1 OR opponent_id = $1) AND status IN ('pending', 'active')`},
	{"unfinished Grimm or arena fights", `SELECT count(*) FROM pve_fights WHERE player_id = $1 AND status = 'active'`},
	{"unfinished dungeon runs", `SELECT count(*) FROM dungeons WHERE player_id = $1 AND status = 'active'`},
	{"open forge sessions", `SELECT count(*) FROM card_upgrade_sessions WHERE player_id = $1 AND status = 'open'`},
}

// others are the keys that can name another player in an exported row.
var others = map[string]bool{
	"player_id": true, "other_player_id": true, "from": true, "user_id": true, "admin_id": true, "target": true,
	"initiator_id": true, "receiver_id": true, "giver_id": true,
	"challenger_id": true, "opponent_id": true, "winner_id": true,
}

var discordID = regexp.MustCompile(`^[0-9]{17,20}$`)

// ErrBadID refuses anything that is not a bare Discord id: the id goes into
// LIKE patterns, and a short one would match other people.
var ErrBadID = errors.New("a Discord id is 17 to 20 digits")

// ErrBusy says what still ties the person to other players or live fights.
type ErrBusy []string

func (e ErrBusy) Error() string { return "not now, still open: " + strings.Join(e, ", ") }

// Count is how many rows about the person one table holds.
type Count struct {
	Table string
	Rows  int64
}

// Export returns a copy of everything stored about the person as json, one
// list of rows per table. Login secrets are left out and other players are
// not named.
func Export(ctx context.Context, pool *pgxpool.Pool, id string, now time.Time) ([]byte, error) {
	if !discordID.MatchString(id) {
		return nil, ErrBadID
	}

	data := make(map[string][]map[string]any)
	// One snapshot, so the tables agree with each other.
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		for _, s := range stores {
			if s.internal {
				continue
			}
			rows, err := tx.Query(ctx, "SELECT to_jsonb(t) FROM "+s.table+" t WHERE "+s.mine, id)
			if err != nil {
				return fmt.Errorf("%s: %w", s.table, err)
			}
			list, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
			if err != nil {
				return fmt.Errorf("%s: %w", s.table, err)
			}
			for _, row := range list {
				for _, column := range s.secret {
					delete(row, column)
				}
				hideOthers(row, id)
			}
			if len(list) > 0 {
				data[s.table] = list
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return json.MarshalIndent(map[string]any{
		"discord_id":  id,
		"exported_at": now.UTC().Format(time.RFC3339),
		"data":        data,
	}, "", "  ")
}

// hideOthers replaces the ids of other players, at any depth: a copy of
// someone's data must not hand out somebody else's.
func hideOthers(v any, id string) {
	switch v := v.(type) {
	case map[string]any:
		for key, value := range v {
			if s, ok := value.(string); ok && others[key] && s != id {
				v[key] = "another player"
				continue
			}
			hideOthers(value, id)
		}
	case []any:
		for _, value := range v {
			hideOthers(value, id)
		}
	}
}

// Erase deletes everything stored about the person in one transaction. The
// history of the players they dealt with stays, without the person's id.
//
// With commit false it does all of it and rolls back, so the counts are what
// a real run would delete. It returns ErrBusy while something open ties them
// to another player, and fails, deleting nothing, if any table still names
// them at the end.
func Erase(ctx context.Context, pool *pgxpool.Pool, id string, commit bool) ([]Count, error) {
	if !discordID.MatchString(id) {
		return nil, ErrBadID
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// With the row held, nothing new can point at the player: an insert
	// waits on its foreign key and then fails. No row is fine, a veteran
	// who never came back has data too.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM players WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, err
	}

	var open ErrBusy
	for _, b := range busy {
		var n int64
		if err := tx.QueryRow(ctx, b.query, id).Scan(&n); err != nil {
			return nil, fmt.Errorf("%s: %w", b.what, err)
		}
		if n > 0 {
			open = append(open, fmt.Sprintf("%d %s", n, b.what))
		}
	}
	if len(open) > 0 {
		return nil, open
	}

	// The other side of a trade or sale keeps its own history, and its
	// balance still adds up: only the name of the counterparty goes.
	if _, err := tx.Exec(ctx, `UPDATE events SET other_player_id = NULL, data = data - 'from'
WHERE other_player_id = $1 AND player_id <> $1`, id); err != nil {
		return nil, fmt.Errorf("history of other players: %w", err)
	}

	var counts []Count
	for _, s := range stores {
		tag, err := tx.Exec(ctx, "DELETE FROM "+s.table+" t WHERE "+s.mine, id)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.table, err)
		}
		if n := tag.RowsAffected(); n > 0 {
			counts = append(counts, Count{s.table, n})
		}
	}

	left, err := sweep(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if len(left) > 0 {
		return nil, fmt.Errorf("nothing was deleted, these tables would still name them: %s", strings.Join(left, ", "))
	}

	if !commit {
		return counts, nil
	}
	return counts, tx.Commit(ctx)
}

// sweep lists every table that names the person in any column. It reads
// whole tables, which is fine for a request the owner runs by hand.
func sweep(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT quote_ident(tablename) FROM pg_tables WHERE schemaname = 'public' ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}

	var left []string
	for _, table := range tables {
		var found bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+table+" t WHERE "+mentions+")", id).Scan(&found); err != nil {
			return nil, fmt.Errorf("%s: %w", table, err)
		}
		if found {
			left = append(left, table)
		}
	}
	return left, nil
}

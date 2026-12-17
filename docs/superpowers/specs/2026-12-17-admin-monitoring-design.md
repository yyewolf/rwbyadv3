# Admin monitoring: event records and /admin/monitoring

Date: 2026-12-17. Status: approved by the owner.

## Why

The owner wants to catch inflation early and spot alt accounts farming
liens or cards for a main, before prod launch. Today nothing records why a
balance changed: ~25 call sites `ant.Inc`/`ant.Dec` `Players.Liens` /
`Players.GoldStars` (Dust) directly, opened boxes and sold listings are
deleted, and card ownership is overwritten in place. The only metrics are
an unused Prometheus counter and a cards-alive gauge, behind a
Prometheus/Grafana/Loki stack the owner finds too heavy for their infra.

The owner wants one place, served by the bot itself, behind Discord login,
where they can "see everything", with a durable record of everything
important.

## Goals

- An append-only record of every important game event, written in the same
  DB transaction as the change it describes.
- `/admin/monitoring` in the existing SvelteKit site (`www`), on the design
  system, readable only by bot admins (`Config.IsAdmin`, `ADMIN_IDS`).
- Sections: Economy, Alt farming, Players (with a per-player drill-down),
  Activity, Cards, Market, Health.
- Inflation visible: money supply over time, faucets vs sinks per day by
  source, balance distribution.
- Alt farming visible: one-way value flows between player pairs, scored and
  ranked, each linking to the pair's event history.
- Remove Prometheus, Grafana and Loki entirely.

## Non-goals

- Actions from the dashboard (freeze, reverse, give/take). Look-only now;
  actions are a later project and will add their own audit trail.
- Automatic punishment or automatic flagging that changes anything in game.
- Alerts / Discord pings (possible later on top of the same data).
- General log search. Normal logs stay on stdout (`kubectl logs`).
- Backfilling history from before this ships (impossible; see opening
  balances below).

## Anti-goals

- A dashboard anyone but an admin can read, or an admin endpoint whose
  check lives only in the frontend.
- A record that can disagree with the balance silently: a money path that
  bypasses the record must be caught (reconciliation, below).
- Recording that can fail a player's action in a way they'd notice beyond
  the action itself failing (it is part of the same transaction, so it
  rolls back with it; it must not add a second failure mode such as a
  network call).
- Reintroducing a separate metrics/logging service.

## Constraints

- Go backend with `ant` ORM over Postgres, River for jobs, huma for the JSON
  API, `web/auth/discord.RequireAuth` for sessions. Migrations are numbered
  in `internal/models/migrations` (next is 00025) with `schema.snapshot.json`.
- Frontend is `www` (SvelteKit, `rwbyadv3/design` workspace).
- Gameplay rules are pinned in `testdata/*.golden` (`task rules`); recording
  must not change any rule output.
- Other sessions share the main checkout (see repo habits): work on a branch
  or worktree.

## Approaches considered

1. **Admin pages in `www` on a single `events` table + daily rollups
   (chosen).** Reuses the site, login and design system; drill-downs are
   clickable links. Cost: charts must be built in Svelte.
2. Plain Go-rendered HTML pages. Faster, but off the design system and a
   second way of building pages.
3. Discord-only `/admin economy` reports. No web surface, but investigating
   a pair in Discord is painful. Kept as a possible later add-on (daily
   alert), not the main tool.

Storage: one append-only `events` table with typed hot columns plus a JSON
payload was chosen over one table per event type (timeline would be split
across a dozen tables; every new feature would need a migration) and over
Prometheus counters (owner rejected the stack; no per-player history).

## Design

### 1. Records

**`events`** (append-only, never updated or deleted by game code):

| column | type | notes |
|---|---|---|
| id | bigserial | ordering |
| at | timestamptz | default now() |
| kind | text | e.g. `liens.change`, `card.created`, `card.moved` |
| source | text | the feature: `daily`, `mission`, `dungeon`, `arena`, `pve`, `duel`, `levelup`, `shop`, `trade`, `market`, `auction`, `upgrade`, `veteran`, `admin`, `preprod`, `lootbox`, `release`… |
| player_id | text | the player it is about |
| other_player_id | text null | counterparty (trade, sale, auction, admin) |
| card_id | uuid null | |
| liens_delta | bigint | 0 when none |
| dust_delta | bigint | 0 when none |
| ref_id | text null | id of the trade/listing/dungeon/etc. it came from |
| data | jsonb | the details (card type, rarity, IV, EV before/after, price, box type, contents…) |

Indexes: `(at)`, `(player_id, at)`, `(other_player_id, at)` partial where
not null, `(kind, at)`, `(card_id)` partial where not null.

A trade or sale writes one row per side (each player's delta, each naming
the other), so per-player sums are a plain `SUM` over `player_id`.

**What is recorded:**

- Money: every change to liens and Dust, with its source. Auction bids
  moving liens into `LiensInAuction` are recorded as `liens.escrow` (wallet
  delta, not supply change) so supply math stays right.
- Cards: `card.created` (source box/drop/reward, type, rarity, IV),
  `card.moved` (how, from, to), `card.released` / destroyed, `card.upgraded`
  (EV before/after, liens spent). Favourites are not recorded.
- Boxes: `box.given`, `box.opened` (type, contents).
- Market: `listing.created`, `listing.sold` (price, fee, buyer, seller),
  `auction.won`.
- Trades: `trade.accepted` (both sides' cards and liens). Offers/declines
  stay in `trades`.
- Players: `player.joined`, `player.levelup`, `badge.granted`,
  `daily.claimed`.
- Admin: every `/admin` action as `admin.*`, actor in `other_player_id`.

**`usage_counts`** (high volume, kept out of the timeline): one row per
`(day, kind, name)` with a count, upserted: `kind` is `command` (full
interaction path from `builder.Interaction`) or `activity_launch`. Counts
only, no per-user rows here (to keep volume down, not for privacy).

**`player_days`**: one row per `(day, player_id)` the player did anything
(any interaction or Activity API call), inserted with `ON CONFLICT DO
NOTHING` (de-duplicated in memory per process per day so it is one write
per player per day). It defines `players.active` (DAU/WAU) and the alt
score's "days active" signal, so a player who only browses still counts.

**`error_logs`**: warn/error slog records (time, level, message, attrs
jsonb), written by an slog handler wrapping the existing one, asynchronous
and buffered so logging never blocks or fails a request; capped by a nightly
prune to the last 10,000 rows.

**Writing:** a small `internal/ledger` package with one entry point per
concern, e.g. `ledger.Liens(ctx, tx, playerID, delta, source, opts...)`,
which applies the balance update **and** inserts the event in the given
transaction. All existing direct `Players.Liens` / `Players.GoldStars`
writes move to it. Card/box/market events are inserted by
`ledger.Record(ctx, tx, Event{…})` at the point of change.

**Guard:** a test that fails if any non-test Go file outside
`internal/ledger` and `internal/models` names `Players.Liens`,
`Players.LiensInAuction` or `Players.GoldStars` in a write, and also any
code path that saves a whole `Player` with a changed balance (the builder
must check whether `Player` saves exist and route them too).

**Opening balances:** the migration inserts one `liens.opening` /
`dust.opening` event per existing player with their current balances, so
from day one `SUM(deltas) == balance` for everyone.

**Reconciliation:** the nightly job compares each player's
`SUM(liens_delta)` and `SUM(dust_delta)` to their balance and stores the
count and total of mismatches; the Health section shows it. A non-zero
drift means a money path bypasses the ledger.

### 2. Daily rollups

A River periodic job (just after midnight UTC, and runnable on demand)
writes **`daily_stats`**: one row per `(day, metric, dimension)` with a
numeric value, e.g. `liens.in / dungeon`, `liens.out / upgrade`,
`supply.liens / -`, `supply.dust / -`, `players.active / -`,
`players.new / -`, `cards.alive / legendary`, `market.volume / -`,
balance percentiles (`balance.p50`, `p90`, `p99`). Charts read
`daily_stats`; "today" is computed live from `events` so the dashboard is
never a day behind. The job is idempotent per day (delete-then-insert for
that day in one transaction).

Raw events are kept forever for now.

### 3. Alt-farming score

Computed nightly into **`pair_flags`** (replaced each run) over a rolling
30-day window, for each ordered pair (giver → receiver) with any transfer:

- value given: liens sent directly in trades + liens overpaid in market
  buys/auction wins vs the card type's recent median price + estimated
  value of cards given in trades (recent median sale price of the type,
  falling back to a rarity default);
- value received back in the same window;
- one-wayness = (given − received) / given;
- giver's share of their own 30-day income sent to this receiver;
- giver weakness signals: account age, level, days active.

Score = a documented weighted combination; the builder picks starting
weights and thresholds, all in one Go file with tests, to be tuned by the
owner after watching real data. The page lists pairs above a minimum flow,
highest score first, with the raw signals shown so the owner can judge.

### 4. API

New huma group `/apis/admin/monitoring/*`, every operation behind
`RequireAuth` **and** an admin check in a Go middleware (403 for
non-admins). Read-only GETs, paginated where lists:

- `overview`: headline numbers and sparklines.
- `economy`: supply series, in/out by source per day, percentiles; range
  param (7d/30d/90d/all).
- `events`: filterable event list (player, other player, kind, source,
  card, date range), cursor-paginated.
- `alts`: `pair_flags` rows.
- `players`: search + list; `players/{id}`: profile, balances,
  reconciliation state, recent events, cards, trades, badges, counterparties.
- `activity`, `cards`, `market`: their series and breakdowns.
- `health`: River job counts by state and recent failures (read from
  River's tables), reconciliation result, `error_logs` with filters.

### 5. Pages (`www/src/routes/admin/monitoring/`)

Left nav with: Overview, Economy, Alt farming, Players, Activity, Cards,
Market, Health, Events. Not logged in → Discord login redirect; logged in
but not admin → a plain "not allowed" page. Charts use **Chart.js**
(owner asked for a popular library; chosen because it is the most widely
used and framework-agnostic, so it does not tie us to Svelte/SvelteKit
versions), wrapped in one small Svelte component/action, styled from the
design system's palette and fonts, and imported only by the admin routes
so the public site's bundles do not grow.
Every player id, card id and ref id links to its drill-down or the
filtered event list.

### 6. Cleanup

Remove: `web/metrics` and its route, the `prometheus/client_golang`
dependency, `docker/{prometheus,grafana,loki}`, the prometheus, grafana and
loki services (and `prom_data` volume) from
`infrastructure/docker-compose.yml`, the chart's `serviceMonitor` values and
template, and any docs/README mentions. Keep pgadmin and riverui.

## Decided by the owner

- Approach 1 (pages in `www`), at `/admin/monitoring`, covering everything,
  not only economy.
- Look-only for now; actions later.
- Drop Prometheus, Grafana and Loki.
- Record everything important (list above accepted as proposed).
- Charts with a popular library (Chart.js picked by Claude on that basis).
- Design approved 2026-12-17.

## Calls made by Claude (owner may override)

- Single `events` table + `usage_counts` + `player_days` + `error_logs` +
  `daily_stats` + `pair_flags`.
- Activity is measured from `player_days` (any interaction), not from
  money events.
- Opening-balance events + nightly reconciliation.
- Raw events kept forever; `error_logs` capped at 10,000.
- 30-day alt window; scoring weights left to the builder, tunable.
- Days in UTC.

## Left to the builder

- Exact event kind names and `data` shapes per kind (documented in
  `internal/ledger`).
- Score weights and thresholds; page layout details.
- Migration split and ordering.

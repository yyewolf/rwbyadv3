# Admin Monitoring Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Record every important game event in Postgres and show it, with economy, alt-farming, player, activity, card, market and health views, at an admin-only `/admin/monitoring` in the site; remove Prometheus, Grafana and Loki.

**Architecture:** A new `internal/ledger` package is the only code that writes balances; it appends `events` rows in the caller's transaction. `internal/monitor` counts usage and active days, captures warn/error logs, and runs a nightly River job that writes `daily_stats`, reconciliation and `pair_flags`. A huma group `/apis/admin/monitoring/*` (Discord session + `Config.IsAdmin`) serves read-only JSON to SvelteKit pages under `www/src/routes/admin/monitoring/`, charted with Chart.js.

**Tech Stack:** Go, `skudra-go/ant` ORM + goose migrations, River, huma v2, SvelteKit (Svelte 5), `@rwby/design-core`, Chart.js.

**Spec:** `docs/superpowers/specs/2026-12-17-admin-monitoring-design.md` (read it first; this plan argues from it).

## Global Constraints

- Look-only: no admin endpoint mutates game state.
- Every admin API operation checks `deps.Config.IsAdmin(playerID)` server-side; non-admins get 403. A frontend check is never the only check.
- Events are written in the same `*models.DB` transaction as the change they describe; recording never makes a network call.
- No code outside `internal/ledger` (and `internal/models`) writes `Players.Liens`, `Players.LiensInAuction` or `Players.GoldStars`.
- `SUM(liens_delta)` per player must equal `liens + liens_in_auction`; `SUM(dust_delta)` must equal `gold_stars`.
- Days are UTC. Raw events are kept forever. `error_logs` capped at 10,000 rows.
- Alt window: 30 days.
- No gameplay rule output changes: `task rules` must pass with no golden changes.
- Next migration number is 00025. Generate with `task db-migrate name=...`; hand-edit only where a step says so; `task db-check` must pass.
- Go tests on this machine: prefix with `GOTMPDIR=~/.cache/go-tmp`. DB tests read `TEST_DATABASE_URL` and `t.Skip` when unset (pattern: `internal/models/auction_db_test.go`); use a fresh throwaway DB (drop/recreate before reruns).
- `www` imports `#lib/…`, not `$lib`. TypeScript stays ^6.
- Shared checkout: work in a worktree on `feat/admin-monitoring`; never `git commit -a`.

## Review Focus

1. **A money path missed by the ledger** (e.g. a whole-struct `UpdateMany` with `ant.F(&models.Players.Liens)`, as in `internal/duels/rewards.go:220-226`): expected the guard test fails, and reconciliation reports drift. Pinned by Task 2 guard test patterns including `ant.F(`.
2. **A conditional spend that fails** (shop/upgrade when the player can't afford it): expected no event and no balance change. Pinned by Task 2 `TestSpendLiensInsufficient`.
3. **Non-admin with a valid session hitting `/apis/admin/monitoring/*` directly**: expected 403, no data. Pinned by Task 8 `TestNonAdminForbidden`.
4. **Logging storm or DB down while capturing error logs**: expected the bot keeps running, records dropped, no recursion. Pinned by Task 5 `TestErrorHandlerNeverBlocks` and `TestErrorHandlerNoRecursion`.
5. **Rollup run twice for the same day, or for a day with no events**: expected identical rows, zeros not gaps. Pinned by Task 6 `TestRollupIdempotent` and `TestRollupEmptyDay`.

---

## File Structure

- `internal/models/monitoring.go`: `Event`, `UsageCount`, `PlayerDay`, `ErrorLog`, `DailyStat`, `PairFlag` models; added to `DB` and probes in `internal/models/db.go`.
- `internal/models/migrations/00025_add_monitoring.up.sql`: tables, indexes, opening-balance inserts.
- `internal/ledger/ledger.go`: `Event`, `Opt`, `Record`. `internal/ledger/money.go`: balance writers. `internal/ledger/kinds.go`: `Kind`, `Source` constants and the documented `Data` shape per kind. `internal/ledger/guard_test.go`.
- `internal/monitor/usage.go`: in-memory counters + flusher. `internal/monitor/errorlog.go`: slog handler. `internal/monitor/rollup.go`: daily stats + reconciliation + prune worker. `internal/monitor/alts.go`: scoring. `internal/monitor/alts_job.go`: pair_flags writer.
- `web/admin/monitoring/*.go`: API handlers, one file per section.
- `www/src/lib/admin/`: API client, `Chart.svelte`, table/link components. `www/src/routes/admin/monitoring/**`: pages.

---

### Task 1: Monitoring tables and opening balances

**Files:**
- Create: `internal/models/monitoring.go`, `internal/models/migrations/00025_add_monitoring.up.sql` (generated, then edited), `internal/models/monitoring_db_test.go`
- Modify: `internal/models/db.go` (add tables to `DB` and probes), `internal/models/migrations/schema.snapshot.json` (generated)

**Interfaces:**
- Produces:
  - `models.Event{ID uuid.UUID; At time.Time; Kind string; Source string; PlayerID string; OtherPlayerID *string; CardID *uuid.UUID; LiensDelta int64; DustDelta int64; RefID *string; Data map[string]any}`, table `events`, `Data` column `jsonb`, `NoTimestamps()`, `At` default `now()` set by ledger (not DB default). `DB.Events`, probe `models.Events`.
  - `models.UsageCount{Day time.Time /* date */; Kind string; Name string; Count int64}`, table `usage_counts`, composite key (day, kind, name). `DB.UsageCounts`, `models.UsageCounts`.
  - `models.PlayerDay{Day time.Time; PlayerID string}`, table `player_days`, composite key (day, player_id). `DB.PlayerDays`, `models.PlayerDays`.
  - `models.ErrorLog{ID uuid.UUID; At time.Time; Level string; Message string; Attrs map[string]any}`, table `error_logs`, `Attrs` jsonb. `DB.ErrorLogs`, `models.ErrorLogs`.
  - `models.DailyStat{Day time.Time; Metric string; Dimension string; Value float64}`, table `daily_stats`, composite key (day, metric, dimension); `Dimension` is `""` when none. `DB.DailyStats`, `models.DailyStats`.
  - `models.PairFlag{GiverID string; ReceiverID string; Score float64; GivenValue int64; ReceivedValue int64; OneWay float64; IncomeShare float64; GiverAgeDays int; GiverLevel int64; GiverDaysActive int; ComputedAt time.Time}`, table `pair_flags`, composite key (giver_id, receiver_id). `DB.PairFlags`, `models.PairFlags`.

- [ ] **Step 1: Write the failing test** `TestMonitoringTablesRoundTrip` in `internal/models/monitoring_db_test.go`: after `Migrate`, insert one of each model and read it back; assert `Event.Data["price"] == float64(250)` after round-trip and `PairFlag.Score == 0.75`.
- [ ] **Step 2: Write the failing test** `TestOpeningBalances`: on a fresh DB, insert a player with `Liens=1200, LiensInAuction=300, GoldStars=4` *before* applying 00025 (use goose `UpTo(24)` via a small test helper, then `Up`); assert exactly one event `kind="liens.opening", source="opening", liens_delta=1500` and one `kind="dust.opening", dust_delta=4` for that player.
- [ ] **Step 3: Run both** with `TEST_DATABASE_URL=… GOTMPDIR=~/.cache/go-tmp go test ./internal/models -run 'TestMonitoringTablesRoundTrip|TestOpeningBalances' -v`. Expected: FAIL (types undefined).
- [ ] **Step 4: Add the models**, run `task db-migrate name=add_monitoring`, then edit the generated SQL to add: indexes `events(at)`, `events(player_id, at)`, `events(other_player_id, at) WHERE other_player_id IS NOT NULL`, `events(kind, at)`, `events(card_id) WHERE card_id IS NOT NULL`, `error_logs(at)`; and at the end:

```sql
INSERT INTO events (id, at, kind, source, player_id, liens_delta, dust_delta, data)
SELECT gen_random_uuid(), now(), 'liens.opening', 'opening', id, liens + liens_in_auction, 0, '{}' FROM players WHERE liens + liens_in_auction <> 0;
INSERT INTO events (id, at, kind, source, player_id, liens_delta, dust_delta, data)
SELECT gen_random_uuid(), now(), 'dust.opening', 'opening', id, 0, gold_stars, '{}' FROM players WHERE gold_stars <> 0;
```
- [ ] **Step 5: Run the tests and** `task db-check`. Expected: PASS, no pending model changes.
- [ ] **Step 6: Commit** `feat(monitoring): event, usage, stats tables with opening balances`.

---

### Task 2: `internal/ledger` core and the guard

**Files:**
- Create: `internal/ledger/ledger.go`, `internal/ledger/money.go`, `internal/ledger/kinds.go`, `internal/ledger/ledger_db_test.go`, `internal/ledger/guard_test.go`

**Interfaces:**
- Consumes: `models.Event`, `DB.Events` (Task 1).
- Produces:
  - `type Kind string`, `type Source string` with constants. Kinds: `liens.change`, `liens.escrow`, `dust.change`, `card.created`, `card.moved`, `card.released`, `card.upgraded`, `box.given`, `box.opened`, `listing.created`, `listing.sold`, `auction.won`, `trade.accepted`, `player.joined`, `player.levelup`, `badge.granted`, `daily.claimed`, `admin.give_liens`, `admin.give_dust`, `admin.give_box`, `admin.other`. Sources: `daily`, `mission`, `dungeon`, `arena`, `pve`, `duel`, `levelup`, `shop`, `trade`, `market`, `auction`, `upgrade`, `veteran`, `admin`, `preprod`, `lootbox`, `release`, `drop`, `begin`, `opening`.
  - `type Event struct{Kind Kind; Source Source; PlayerID string; OtherPlayerID string; CardID *uuid.UUID; LiensDelta, DustDelta int64; RefID string; Data map[string]any}`.
  - `type Opt func(*Event)`; `WithOther(playerID string) Opt`, `WithCard(id uuid.UUID) Opt`, `WithRef(id string) Opt`, `WithData(key string, v any) Opt`.
  - `Record(ctx context.Context, tx *models.DB, evs ...Event) error`: one batched insert; empty `OtherPlayerID`/`RefID` → NULL; `At = time.Now().UTC()`.
  - `Liens(ctx, tx *models.DB, playerID string, delta int64, src Source, opts ...Opt) error`: `Inc` wallet, records `liens.change`. No-op (no event) when delta is 0.
  - `SpendLiens(ctx, tx *models.DB, playerID string, price int64, src Source, opts ...Opt) (bool, error)`: conditional `Dec` where `liens >= price` (same query shape as `internal/commands/shop/shop.go:520-527`); records `liens.change` with `-price` only when a row updated.
  - `Dust(…)`, `SpendDust(…)`: same as above on `GoldStars`, kind `dust.change`.
  - `Escrow(ctx, tx *models.DB, playerID string, amount int64, src Source, opts ...Opt) error`: positive moves wallet → `LiensInAuction`, negative moves back. Records `liens.escrow` with `LiensDelta 0` and `Data{"wallet": -amount, "escrow": amount}`.
  - `PayFromEscrow(ctx, tx *models.DB, payerID, payeeID string, amount int64, src Source, opts ...Opt) error`: `Dec` payer `LiensInAuction`, `Inc` payee `Liens`; records two `liens.change` rows (`-amount` payer with other=payee, `+amount` payee with other=payer).
  - `SetLiens(ctx, tx *models.DB, playerID string, value int64, src Source) error`: reads the current wallet in tx, writes `value`, records delta `value - current` (preprod only).
  - `Transfer(ctx, tx *models.DB, from, to string, amount int64, src Source, opts ...Opt) error`: `Dec` from / `Inc` to; two rows naming each other.
  - Doc comment in `kinds.go` listing each kind's `Data` keys (exact keys are the builder's call; keep them stable once written).

- [ ] **Step 1: Write failing DB tests** in `ledger_db_test.go`:
  - `TestLiensRecords`: `Liens(+500, SourceDaily)` → balance +500, one event `liens.change/daily/500`.
  - `TestSpendLiensInsufficient`: wallet 100, `SpendLiens(150)` → `false, nil`, balance 100, zero events.
  - `TestEscrowKeepsSupply`: `Escrow(+200)` then `PayFromEscrow(bidder→seller, 200)`; assert for both players `SUM(liens_delta) == liens + liens_in_auction`.
  - `TestTransferPair`: `Transfer(a→b, 300)` → two rows, a's `other_player_id == b`, b's == a.
  - `TestRollbackDropsEvent`: `tx` returning an error after `Liens` → no event, no balance change.
- [ ] **Step 2: Write the failing guard** `TestNoDirectBalanceWrites` in `guard_test.go`: walk the repo's non-test `.go` files outside `internal/ledger/` and `internal/models/`; fail with file:line on any match of
  `ant\.(Inc|Dec|Set|F)\(&models\.Players\.(Liens|LiensInAuction|GoldStars)\b`.
  (`ant.Gte(&models.Players.Liens…)` read conditions are allowed.)
- [ ] **Step 3: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/ledger -v` (with `TEST_DATABASE_URL`). Expected: DB tests fail (undefined), guard fails listing ~29 sites.
- [ ] **Step 4: Implement** `ledger.go`, `money.go`, `kinds.go`. Mark the guard `t.Skip("enabled in Task 3")` *only* if needed to keep this commit green. Task 3 removes the skip.
- [ ] **Step 5: Run the DB tests.** Expected: PASS.
- [ ] **Step 6: Commit** `feat(ledger): balance writes that record events`.

---

### Task 3: Route every balance write through the ledger

**Files (modify):** `internal/commands/inventory/remove/remove.go:184`, `internal/commands/market/auctions/end.go:195-210`, `internal/commands/preprod/command.go:192`, `internal/commands/shop/shop.go:520-540`, `internal/commands/missions/worker.go:157`, `internal/commands/admin/admin.go:215-255`, `internal/dungeons/run_db.go:89`, `internal/loots/money.go:44-50`, `internal/notifications/playerLevelUp.go:135-142`, `internal/duels/rewards.go:218-226`, `internal/pve/rewards.go:76`, `internal/arenas/loot.go:42`, `internal/trades/accept.go:185-193`, `internal/veterans/claim.go:61`, `internal/upgrade/engine.go:168-175`, `web/market/api/auctions.go:180-200`, `web/market/api/listings.go:115-125`, and `internal/commands/rewards/daily/daily.go` if it writes balances.

**Interfaces:**
- Consumes: Task 2 functions.
- Mapping: plain rewards → `Liens`/`Dust` with their source; shop/upgrade conditional spends → `SpendLiens`/`SpendDust` (keep each call site's existing "not enough" behaviour on `false`); trade lien legs → `Transfer(…, SourceTrade, WithRef(tradeID))`; market listing sale → `Transfer(buyer→seller, price)` plus `Liens(seller, -fee)` if a fee exists (`sellerEarnings != listing.Price`), ref = listing id; auction bid → `Escrow`; outbid refund → `Escrow(-amount)`; auction end → `PayFromEscrow`; admin → `Liens`/`Dust` with `SourceAdmin, WithOther(adminID)`; preprod → `SetLiens(SourcePreprod)`.
- `internal/duels/rewards.go`: drop `winner.Liens +=` and `ant.F(&models.Players.Liens)` from the `UpdateMany`; call `ledger.Liens(ctx, tx, winner.ID, out.WinnerLiens, SourceDuel, WithRef(duelID))` and keep the in-memory `winner.Liens` updated for any later display.
- `internal/loots/money.go` `PickedUp`: source comes from the caller. Add a `Source ledger.Source` field to `Liens` loot set where loot is built (dungeon/daily); default `SourceDungeon` if empty.
- Level-up rewards in `notifications/playerLevelUp.go`: if they run outside a transaction, wrap the balance + box insert in `deps.DB.Tx`.

- [ ] **Step 1: Remove the guard's skip.** Run `GOTMPDIR=~/.cache/go-tmp go test ./internal/ledger -run TestNoDirectBalanceWrites`. Expected: FAIL listing the sites.
- [ ] **Step 2: Convert each site.** Rerun the guard after each file until it passes.
- [ ] **Step 3: Write failing DB test** `TestTradeAcceptRecordsBothSides` in `internal/trades/accept_db_test.go` (or extend the existing trade DB test): accept a trade with 300 liens offered; assert two `liens.change/trade` rows with `ref_id` = trade id and opposite `other_player_id`.
- [ ] **Step 4: Run** full `GOTMPDIR=~/.cache/go-tmp go test ./...` (with `TEST_DATABASE_URL`) and `task rules`. Expected: PASS, no golden changes.
- [ ] **Step 5: Commit** `refactor: every balance change goes through the ledger`.

---

### Task 4: Card, box, market, trade, player and admin events

**Files (modify):** `internal/lootbox/open.go` (box.opened + card.created per card), `internal/lootbox/grant.go`, `internal/drops/drops.go:116`, `internal/commands/shop/shop.go:454,496`, `internal/commands/missions/worker.go:170`, `internal/dungeons/run_db.go:96`, `internal/arenas/loot.go:51`, `internal/veterans/claim.go:52-57`, `internal/notifications/playerLevelUp.go:131`, `internal/commands/admin/admin.go:320`, `internal/commands/general/begin/begin.go:148-160` (player.joined + box.given), `internal/commands/preprod/command.go:118` (box.given) → `box.given`; `internal/trades/accept.go:167` → `card.moved` per card + one `trade.accepted` per side; `web/market/api/listings.go:94-130` → `card.moved` + `listing.sold`; `internal/commands/market/listings/add.go` → `listing.created`; `internal/commands/market/auctions/end.go:178,215` and `web/market/api/auctions.go` → `card.moved` + `auction.won`; `internal/commands/inventory/remove/remove.go` → `card.released`; `internal/upgrade/engine.go` bank/miss → `card.upgraded` (`Data{"ev_before","ev_after","pushes"}`); `internal/notifications/playerLevelUp.go` → `player.levelup` (`Data{"from","to"}`); `internal/badges/award.go:27` → `badge.granted`; daily claim → `daily.claimed`; `internal/commands/admin/admin.go` every handler → its `admin.*` kind with `OtherPlayerID = adminID`, replacing the existing `logAction` call.

**Interfaces:**
- Consumes: `ledger.Record`, kinds, options (Task 2).
- `card.created` Data: `{"type","rarity","iv","box_type"}`. `card.moved` Data: `{"how": "trade"|"market"|"auction", "from"}`, player = new owner, other = old owner. `listing.sold` written once per side: seller row (other = buyer) and buyer row (other = seller), Data `{"price","fee","card_type","rarity"}`. Other shapes: builder's call, documented in `kinds.go`.

- [ ] **Step 1: Write failing DB tests:** `TestOpenBoxRecords` (in `internal/lootbox`): opening one classic box → one `box.opened` and one `card.created` per card with `data.type` set. `TestListingSaleRecords` (in `web/market/api`, alongside `search_db_test.go`): a sale → `card.moved` for the buyer + two `listing.sold` rows with `data.price` = listing price.
- [ ] **Step 2: Run them.** Expected: FAIL (no events).
- [ ] **Step 3: Add the `Record` calls** at each site, inside the existing transaction.
- [ ] **Step 4: Run** `GOTMPDIR=~/.cache/go-tmp go test ./...` and `task rules`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ledger): record cards, boxes, market, trades, players, admin actions`.

---

### Task 5: Usage counts, active days and error capture

**Files:**
- Create: `internal/monitor/usage.go`, `internal/monitor/usage_test.go`, `internal/monitor/errorlog.go`, `internal/monitor/errorlog_test.go`
- Modify: `internal/builder/middleware.go` (count + seen), `internal/activities/launch.go` (count `activity_launch`), `web/activity/handler.go` (seen, in the authenticated middleware), `cmd/bot/main.go:42` (wrap the JSON handler), `internal/deps` (hold `*monitor.Usage`), app start/stop (start and flush the usage flusher and error writer)

**Interfaces:**
- Produces:
  - `monitor.NewUsage(db *models.DB) *monitor.Usage`; `(*Usage).Count(kind, name string)`; `(*Usage).Seen(playerID string)`; `(*Usage).Run(ctx context.Context)` flushes every 30s and on ctx end; `(*Usage).Flush(ctx) error`. Counts upsert `count = usage_counts.count + EXCLUDED.count`; seen inserts `ON CONFLICT DO NOTHING`; `Seen` de-duplicates in memory per UTC day.
  - `monitor.NewErrorHandler(inner slog.Handler) *monitor.ErrorHandler` (implements `slog.Handler`, forwards everything to inner, queues records at `>= slog.LevelWarn` into a buffered channel of 1024, drops when full); `(*ErrorHandler).Start(ctx context.Context, db *models.DB)` starts the writer that batch-inserts `error_logs`; writer failures are logged through `inner` only.
  - Command name: `interactionPath(e)` already in the middleware; kind `command`.

- [ ] **Step 1: Write failing tests:**
  - `TestUsageAggregates` (no DB): 3× `Count("command","/daily")` + 1× `/shop` → pending map `{/daily:3, /shop:1}`; `Seen("42")` twice → one pending row.
  - `TestUsageFlushUpserts` (DB): two flushes of `/daily` ×2 → row count 4.
  - `TestErrorHandlerNeverBlocks`: no writer started, log 5,000 errors → returns promptly (under 1s), inner got all 5,000.
  - `TestErrorHandlerNoRecursion`: writer with a DB whose insert always fails → no records from the writer itself are queued (queue length stays 0 after the failure).
  - `TestErrorHandlerLevels`: Info not queued, Warn and Error queued with attrs flattened to a map.
- [ ] **Step 2: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/monitor -v`. Expected: FAIL.
- [ ] **Step 3: Implement**, wire into the middleware, Activity auth path, launch, `main.go` and app lifecycle.
- [ ] **Step 4: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/monitor ./internal/builder/... -v`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(monitor): command counts, active days, warn/error capture`.

---

### Task 6: Nightly rollup, reconciliation and prune

**Files:**
- Create: `internal/monitor/rollup.go`, `internal/monitor/rollup_db_test.go`
- Modify: `internal/app/cleanup.go:118-146` (register worker + periodic job)

**Interfaces:**
- Consumes: Tasks 1, 5 tables.
- Produces:
  - `monitor.RollupArgs{Day string /* YYYY-MM-DD, empty = yesterday UTC */}` (`Kind() = "monitor_rollup"`), `monitor.RollupWorker{DB *models.DB}`.
  - `monitor.Rollup(ctx context.Context, db *models.DB, day time.Time) error`: in one transaction, delete then insert that day's `daily_stats`.
  - `monitor.Today(ctx context.Context, db *models.DB) ([]models.DailyStat, error)`: same metrics computed live for the current UTC day (used by the API).
  - Metrics (metric / dimension): `liens.in`/source and `liens.out`/source (sum of positive / negative `liens_change` deltas, excluding `opening`); `dust.in`/source, `dust.out`/source; `supply.liens`/"" (sum `liens + liens_in_auction` at run time; for past days, previous day's supply + net in − out); `supply.dust`/""; `balance.p50`, `balance.p90`, `balance.p99`/""; `players.active`/"" (count `player_days`); `players.new`/"" (`player.joined`); `cards.created`/rarity; `cards.released`/""; `cards.alive`/rarity (snapshot); `boxes.opened`/box_type; `market.sales`/"", `market.volume`/""; `trades.accepted`/""; `upgrade.spent`/""; `command`/name and `activity_launch`/"" (copied from `usage_counts`); `recon.mismatched_players`/"" and `recon.drift_liens`/"" and `recon.drift_dust`/"".
  - Reconciliation: players where `SUM(liens_delta) <> liens + liens_in_auction` or `SUM(dust_delta) <> gold_stars`; drift = sum of absolute differences.
  - Prune: delete `error_logs` beyond the newest 10,000.
  - Schedule: `river.NewPeriodicJob(cron "10 0 * * *", …, &river.PeriodicJobOpts{ID: "monitor_rollup"})`.

- [ ] **Step 1: Write failing DB tests:** `TestRollupSums` (seed events for one day: +500 daily, +200 dungeon, −300 shop → `liens.in/daily=500`, `liens.in/dungeon=200`, `liens.out/shop=-300`); `TestRollupIdempotent` (run twice → same rows, same count); `TestRollupEmptyDay` (no events → `liens.in` absent is fine, but `players.active=0`, `supply.liens` present); `TestReconciliationDrift` (bump a balance by raw SQL → `recon.mismatched_players=1`, `recon.drift_liens` = the bump); `TestPruneErrorLogs` (10,005 rows → 10,000 newest remain).
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement and register the job.**
- [ ] **Step 4: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/monitor -v`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(monitor): nightly daily_stats, reconciliation, error log prune`.

---

### Task 7: Alt-farming score

**Files:**
- Create: `internal/monitor/alts.go`, `internal/monitor/alts_test.go`, `internal/monitor/alts_job.go`, `internal/monitor/alts_db_test.go`
- Modify: `internal/app/cleanup.go` (worker + periodic job `monitor_alts`, cron `20 0 * * *`)

**Interfaces:**
- Produces:
  - `type PairSignals struct{Given, Received int64; GiverIncome int64; GiverAgeDays int; GiverLevel int64; GiverDaysActive int}`.
  - `Score(s PairSignals) (score, oneWay, incomeShare float64)`:
    - `oneWay = (Given − Received) / Given`, clamped to [0,1]; 0 when Given is 0.
    - `incomeShare = Given / GiverIncome`, clamped to [0,1]; 1 when income is 0 and Given > 0.
    - `weakness = 0.5·[age < 14] + 0.25·[level < 10] + 0.25·[daysActive < 7]`.
    - `score = oneWay · incomeShare · (1 + weakness)`.
  - `const MinFlow = 5000`: pairs with `Given < MinFlow` are not stored.
  - `CardValue(ctx, db, cardType string, rarity int, prices map[string]int64) int64`: median `listing.sold` price of the type in the last 30 days from `prices` (preloaded once per run), else `rarityDefault[rarity]` (constants in `alts.go`).
  - Given value per (giver→receiver) over 30 days: liens the giver transferred to the receiver in trades + `CardValue` of cards the giver moved to the receiver in trades + overpay on market/auction (`max(0, price − CardValue)` where the giver is the buyer and the receiver the seller).
  - `ComputeAlts(ctx context.Context, db *models.DB, now time.Time) error`: replaces `pair_flags` in one transaction.

- [ ] **Step 1: Write failing table test** `TestScore` with exact cases: `{Given 10000, Received 0, Income 10000, Age 3, Level 2, Days 2}` → `oneWay 1, share 1, score 2.0`; `{Given 10000, Received 10000, …}` → `score 0`; `{Given 10000, Received 2000, Income 40000, Age 400, Level 50, Days 30}` → `oneWay 0.8, share 0.25, score 0.2`; `{Given 0,…}` → all 0.
- [ ] **Step 2: Write failing DB test** `TestComputeAltsFlagsFunnel`: a new level-1 player trades 3 times 3,000 liens to a main with nothing back; a balanced pair trades 6,000 each way → only the funnel pair is in `pair_flags`, with `score > 1`.
- [ ] **Step 3: Run.** Expected: FAIL.
- [ ] **Step 4: Implement and register the job.**
- [ ] **Step 5: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/monitor -run 'Score|Alts' -v`. Expected: PASS.
- [ ] **Step 6: Commit** `feat(monitor): nightly alt-farming pair score`.

---

### Task 8: Admin monitoring API

**Files:**
- Create: `web/admin/monitoring/handler.go` (registration + admin middleware), `overview.go`, `economy.go`, `events.go`, `alts.go`, `players.go`, `activity.go`, `cards.go`, `market.go`, `health.go`, `handler_db_test.go`
- Modify: `web/routes.go:117-123` (register `/apis/admin/monitoring`), `web/auth/discord/redirects.go` (add `RedirectAdmin = "admin"`) and `web/session/session.go` `GetRedirectForW` (`"admin"` → `/admin/monitoring/`)

**Interfaces:**
- Consumes: tables (Task 1), `monitor.Today` (Task 6).
- Produces (all `GET`, JSON, under `/apis/admin/monitoring`, all with `huma.Middlewares{auth.DiscordHandler.RequireAuth(g, discord.WithRedirect(discord.RedirectAdmin)), requireAdmin}` and `Security: discord.SessionSecurity`):
  - `requireAdmin(api huma.API, cfg *env.Config) func(huma.Context, func(huma.Context))`: reads `websession.GetSessionFromContext`, 403 unless `cfg.IsAdmin(session.PlayerID)`.
  - `/me` → `{isAdmin: bool}` (lets the page show "not allowed" without probing others).
  - `/overview` → headline numbers + 30-day series for supply, net flow, active players, new players.
  - `/economy?range=7d|30d|90d|all` → `{supply: [{day, liens, dust}], flows: [{day, source, in, out}], percentiles: [{day, p50, p90, p99}]}` from `daily_stats` + `Today`.
  - `/events?player=&other=&kind=&source=&card=&from=&to=&cursor=&limit=` → `{items: [...], nextCursor}`; cursor = `at|id`; limit default 50, max 200; newest first.
  - `/alts` → `pair_flags` ordered by score desc, with both usernames.
  - `/players?q=&cursor=` (search by username or id) and `/players/{id}` → profile, balances, recon state (`sum deltas` vs balance), last 50 events, cards (count by rarity + top 20 by value), trades (last 20), badges, top 10 counterparties by event count.
  - `/activity?range=` → commands by name, activity launches, active/new players, and dungeon, duel, arena, PvE counts and win rates from their existing tables.
  - `/cards?range=` → created by rarity, alive by rarity, boxes opened by type, upgrade spend and success (banks vs misses).
  - `/market?range=` → sales count/volume per day, median price per card type (top 20 by volume), open listings/auctions.
  - `/health` → River job counts by state + last 20 failed jobs (query `river_job` directly), latest recon metrics, `error_logs` (filters `level`, `q`, cursor).

- [ ] **Step 1: Write failing tests** in `handler_db_test.go` using `humatest` (follow `web/activity/handler_test.go` for session setup): `TestNonAdminForbidden` (valid session, not in `ADMIN_IDS` → 403 on `/overview`, `/events`, `/players/x`); `TestNoSessionRedirects` (→ the same unauthorized response `RequireAuth` gives today); `TestEventsFilterAndCursor` (seed 120 events → pages of 50/50/20, filtered by `player` returns only theirs); `TestPlayerRecon` (player with drift → `recon.ok=false`).
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement** handlers and registration.
- [ ] **Step 4: Run** `GOTMPDIR=~/.cache/go-tmp go test ./web/... -v`. Expected: PASS. Check `/apis/docs` lists the group.
- [ ] **Step 5: Commit** `feat(web): admin monitoring API`.

---

### Task 9: Admin pages shell, chart component, Overview and Economy

**Files:**
- Create: `www/src/lib/admin/api.ts` (typed fetchers using `#lib/request`), `www/src/lib/admin/Chart.svelte`, `www/src/lib/admin/Nav.svelte`, `www/src/routes/admin/monitoring/+layout.svelte`, `+layout.ts`, `+page.svelte` (Overview), `economy/+page.svelte`
- Modify: `www/package.json` (add `chart.js`)

**Interfaces:**
- Consumes: Task 8 endpoints.
- Produces: `Chart.svelte` props `{type: 'line'|'bar'; labels: string[]; series: {label: string; data: number[]; stack?: string}[]; height?: number}`, colors and fonts from `@rwby/design-core` tokens, `chart.js` registered with only the controllers used (tree-shaken), destroyed on unmount. Imported only from `#lib/admin/*`, so `chart.js` must not show up in any non-admin route chunk.
- Layout: calls `/me`; no session → follows the API's redirect to Discord login; `isAdmin=false` → "You're not allowed here." page; otherwise left nav: Overview, Economy, Alt farming, Players, Activity, Cards, Market, Health, Events.

- [ ] **Step 1: Write failing vitest** `www/src/lib/admin/api.test.ts`: `economySeries()` turns a sample `/economy` payload into Chart.svelte `series` (in = positive stacked by source, out = negative), asserting exact arrays.
- [ ] **Step 2: Run** `npm run test -w www`. Expected: FAIL.
- [ ] **Step 3: Implement** `api.ts`, `Chart.svelte`, layout, Overview (headline tiles + four line charts), Economy (supply line, in/out stacked bar by source, percentiles line, range switch 7d/30d/90d/all).
- [ ] **Step 4: Run** `npm run test -w www && npm run check -w www && npm run build -w www`; grep the build output: `chart.js` code appears only in chunks used by `admin/monitoring`. Expected: all pass.
- [ ] **Step 5: Commit** `feat(www): admin monitoring shell, overview and economy`.

---

### Task 10: Remaining pages

**Files:**
- Create under `www/src/routes/admin/monitoring/`: `alts/+page.svelte`, `players/+page.svelte`, `players/[id]/+page.svelte` (or `players/+page.svelte?id=`, whichever the static adapter supports, as in `market/listings`), `activity/+page.svelte`, `cards/+page.svelte`, `market/+page.svelte`, `health/+page.svelte`, `events/+page.svelte`
- Create: `www/src/lib/admin/EventTable.svelte`, `PlayerLink.svelte`

**Interfaces:**
- Consumes: Task 8 endpoints, Task 9 components.
- Every player id → player page; every ref/card id → Events filtered by it. Alt rows show score plus raw signals (given, received, one-way, income share, age, level, days active) and link to Events filtered `player=giver&other=receiver`. Events page filters are in the URL query, so links are shareable.

- [ ] **Step 1: Write failing vitest** for `EventTable` formatting helper `formatEvent(e)` (e.g. `liens.change` +500 daily → `"+500 Ⱡ · daily"`; `card.moved` → `"card moved (trade) from <other>"`).
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement the pages.**
- [ ] **Step 4: Run** `npm run test -w www && npm run check -w www && npm run build -w www`. Expected: PASS. Then run the bot locally (`run` skill), log in as an admin, open every page, and check that a non-admin account gets the "not allowed" page. Attach screenshots to the hand-back.
- [ ] **Step 5: Commit** `feat(www): alt farming, players, activity, cards, market, health, events pages`.

---

### Task 11: Remove Prometheus, Grafana and Loki

**Files:**
- Delete: `web/metrics/`, `docker/prometheus/`, `docker/grafana/`, `docker/loki/`
- Modify: `web/routes.go` (drop `metrics` import and route), `infrastructure/docker-compose.yml` (drop `prometheus`, `grafana`, `loki` services and `prom_data` volume; keep postgresql, pgadmin, riverui), `charts/rwbyadv3/values.yaml:69-73` and the chart's ServiceMonitor template, `go.mod`/`go.sum` (`go mod tidy`), README/docs mentions (`rtk proxy grep -rniE "prometheus|grafana|loki" --exclude-dir=node_modules .`)

- [ ] **Step 1: Delete and edit as listed.**
- [ ] **Step 2: Verify** `rtk proxy grep -rniE "prometheus|grafana|loki|/apis/metrics" --exclude-dir=node_modules --exclude-dir=.git . | grep -v docs/superpowers` returns nothing; `go build ./... && GOTMPDIR=~/.cache/go-tmp go test ./...` passes; `helm template charts/rwbyadv3` renders; `docker compose -f infrastructure/docker-compose.yml config` is valid.
- [ ] **Step 3: Commit** `chore: drop prometheus, grafana and loki`.

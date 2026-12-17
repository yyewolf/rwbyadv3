# EV Upgrade Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Cards gain an EV stat (0–15) that players raise with liens through a push-your-luck `/upgrade` minigame, as a lien sink.

**Architecture:** `models.Card` gets `EffortValue` and an `EffectiveIV()` helper (IV + EV) that every stat computation and fight snapshot uses. A new `internal/upgrade` package holds the pure rules (fees, odds, session steps), pinned in a rulebook golden, plus a DB engine (start, push, bank, idle auto-bank via River). A new `/upgrade` command and an Upgrade button on `/info` drive it with Discord buttons. Web views, the Activity and the shared `GameCard` show EV next to IV.

**Tech Stack:** Go, disgo handlers, `skudra-go/ant` ORM + goose migrations (`task db-migrate`), River jobs, `internal/rulebook` goldens, Svelte 5 (`design/core`, `www`).

**Spec:** `docs/superpowers/specs/2026-12-17-ev-upgrade-design.md`

## Global Constraints

- `EVCap = 15`, `FeeBase = 5000`, `FeeGrowth = 1.2`, `P0 = 0.55`, `PushDecay = 0.7`, `EVPenalty = 0.04`, `IdleTimeout = 10 * time.Minute`.
- Effective Value = IV + EV and **may exceed 100** (owner decision).
- A miss never lowers a card's EV; only the fee and unbanked EV are lost.
- The fee depends on the card's current EV only. The fee is destroyed (never credited anywhere).
- Release payout (`remove.Payout`) ignores EV.
- **Anti-cheese:** rolls come from an unpredictable server-side source (a `math/rand` source seeded from `crypto/rand` per roll, or `crypto/rand` directly). Never derive them from the session id, the time, a stored seed or anything the client sends. Tests may inject a fixed source; production code never does.
- **Anti-cheese:** a fee is never refunded, whatever happens to the card or the session.
- **Anti-cheese:** a button from a finished session, or a Start button pressed again, can never reopen, replay or continue an old session. Start always charges a new fee and opens a new session; Push/Bank on a non-open session is `ErrSessionClosed`.
- Liens check is `Players.Liens >= fee` with an atomic `ant.Dec`, as the shop does (`internal/commands/shop/shop.go:520-531`).
- Players see IV as **Value**. EV copy: `Value 71.23% · EV +6`; EV is shown only when it is above 0.
- Every rule-bearing value appears in a `testdata/rules.golden`; run `task rules`, then `task rules-update` for intended diffs, and mention the golden diff in the commit.
- Go tests: `GOTMPDIR=~/.cache/go-tmp`. DB tests need `TEST_DATABASE_URL` (they skip without it).
- Shared checkout: `git add` only the files of the task, never `commit -a`. Check `git branch --show-current` and `git diff --cached --stat` before committing.

## Review Focus

- Double-clicking Push or Bank (two concurrent interactions): each press is applied once, and EV is banked once. Tested in Task 5.
- The card is traded, sold or released while a session is open: Bank applies nothing to anyone's card and ends the session cleanly. Tested in Task 5.
- The player can't afford the fee: refused, no session, balance unchanged. Tested in Task 5.
- The card is already at `EVCap`, or is listed, on a mission or in an open trade: refused before any fee is taken. Tested in Task 5.
- Pressing Push after the idle timeout (job not yet run): the session auto-banks, and the push is refused with "session over". Tested in Task 5.

---

### Task 1: EV on the card model

**Files:**
- Modify: `internal/models/models.go` (Card struct at :187; new `CardUpgradeSession` model; register it wherever other models are registered in this file)
- Modify: `internal/models/enums.go` (new `UpgradeStatus`)
- Modify: `internal/models/card.go` (`FullString`, `PartialString`, `Message` Value line, `ComputedStats`)
- Create: `internal/models/migrations/00024_add_card_upgrades.up.sql` (generated) + `schema.snapshot.json`
- Test: `internal/models/card_test.go`, `internal/models/rules_test.go`

**Interfaces:**
- Produces:
  - `models.Card.EffortValue int` (column `effort_value`, NOT NULL, existing rows 0)
  - `func (c *Card) EffectiveIV() float64` = `c.IndividualValue + float64(c.EffortValue)`
  - `models.CardUpgradeSession{ID uuid.UUID; CreatedAt, UpdatedAt time.Time; PlayerID string; CardID uuid.UUID; StartEV int; Unbanked int; Pushes int; Fee int64; Status UpgradeStatus; ExpiresAt time.Time; Player *Player}`, table `card_upgrade_sessions`, accessor `db.CardUpgradeSessions` / field set `models.CardUpgradeSessions`
  - `type UpgradeStatus string` with `UpgradeOpen = "open"`, `UpgradeBanked = "banked"`, `UpgradeMissed = "missed"`

- [ ] **Step 1: Write the failing tests** in `card_test.go`:
  - `TestEffectiveIVAddsEV`: `(&Card{IndividualValue: 98, EffortValue: 15}).EffectiveIV() == 113`.
  - `TestComputedStatsUseEV`: for a known card type (as other tests in the file do), `ComputedStats()` with `IndividualValue: 50, EffortValue: 10` equals `cards.ComputeStats(def, level, 60, rarity, buffs)`.
  - `TestStringsShowEV`: `PartialString()` contains `(71.23% · EV +6)` for IV 71.23, EV 6; with EV 0 it contains `(71.23%)` and no `EV`.
- [ ] **Step 2: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/models -run 'EffectiveIV|ComputedStatsUseEV|StringsShowEV'`. Expected: FAIL (no `EffortValue` field).
- [ ] **Step 3: Implement** the field, `EffectiveIV`, the session model and enum. `ComputedStats` passes `c.EffectiveIV()`. `FullString`, `PartialString` and the `Message` "Value :" line append ` · EV +N` when EV > 0. Add a "Rarities"-style line to `rules_test.go`: `b.Rule("effective value of IV 98 EV 15", ...)`.
- [ ] **Step 4: Generate the migration**: `task db-migrate name=add_card_upgrades`. Review the SQL: the `effort_value` column must be `NOT NULL DEFAULT 0` then `DROP DEFAULT` (same shape as `00023_add_box_drops.up.sql`). Then `task db-check` passes.
- [ ] **Step 5: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/models` then `task rules-update`. Expected: PASS; the golden diff adds only the new rule line.
- [ ] **Step 6: Commit** `feat(upgrade): EV on cards and the upgrade session model`.

### Task 2: Fights use effective Value

**Files:**
- Modify: `internal/duels/engine.go:226` (`snapshot`), `internal/pve/state.go:141` (`snapshot`), `internal/live/store.go:141` (`dbStore.Fighter`), `internal/live/store.go:246` (`dbStore.RunFighter`)
- Test: `internal/duels/*_test.go`, `internal/pve/state_test.go`

**Interfaces:**
- Consumes: `(*models.Card).EffectiveIV()` (Task 1).

- [ ] **Step 1: Write failing tests**: `TestSnapshotUsesEffectiveIV` in `pve` and in `duels`: `snapshot(&models.Card{CardType: "ruby", IndividualValue: 90, EffortValue: 15, ...}).IV == 105`.
- [ ] **Step 2: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/pve ./internal/duels -run SnapshotUsesEffectiveIV`. Expected: FAIL (90).
- [ ] **Step 3: Implement**: all four sites set `IV: card.EffectiveIV()`.
- [ ] **Step 4: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/pve ./internal/duels ./internal/live` and `task rules`. Expected: PASS, no golden diff (all existing cards have EV 0).
- [ ] **Step 5: Commit** `feat(upgrade): fights snapshot IV + EV`.

### Task 3: Upgrade rules (pure)

**Files:**
- Create: `internal/upgrade/rules.go`, `internal/upgrade/rules_test.go`, `internal/upgrade/testdata/rules.golden`

**Interfaces:**
- Produces:
  - constants from Global Constraints (`EVCap`, `FeeBase`, `FeeGrowth`, `P0`, `PushDecay`, `EVPenalty`, `IdleTimeout`)
  - `func Fee(ev int) int64`: `round(FeeBase × FeeGrowth^ev)`
  - `func HitChance(ev, push int) float64`: `P0 × PushDecay^push × (1 − EVPenalty × ev)`, where `ev` is card EV plus unbanked and `push` is 0-based
  - `type Step int` with `StepHit`, `StepMiss`, `StepCapped` (a hit that reached `EVCap`, so the session banks)
  - `type State struct{ StartEV, Unbanked, Pushes int }` and `func (s State) Push(rng *rand.Rand) (State, Step)`: rolls `rng.Float64() < HitChance(s.StartEV+s.Unbanked, s.Pushes)`. A hit gives `Unbanked+1, Pushes+1`. A miss gives `Unbanked 0`. A hit reaching `EVCap` gives `StepCapped`.
  - `func AverageCostToMax(bankAfter int, runs int, seed int64) float64`: simulates sessions from EV 0, banking after `bankAfter` hits (or the cap) and paying `Fee(ev)` per session, and returns the mean liens to reach `EVCap`.

- [ ] **Step 1: Write failing tests**:
  - `TestFeeTable`: `Fee(0)==5000`, `Fee(5)==12442`, `Fee(10)==30959`, `Fee(14)==64196`.
  - `TestHitChance`: `HitChance(0,0)==0.55`; `HitChance(14,0)` ≈ `0.242` (±1e-9); `HitChance(0,1)` ≈ `0.385`.
  - `TestPushNeverExceedsCap`: from `State{StartEV: 14}` with an rng that always hits (seed found by test or a stub source), the first push returns `StepCapped` and `Unbanked==1`.
  - `TestMissDropsUnbanked`: from `State{StartEV: 3, Unbanked: 2, Pushes: 2}` with a miss, the result is `Unbanked==0`, `StepMiss`.
  - `TestBankingEachHitIsCheapest`: `AverageCostToMax(1, 2000, 1) < AverageCostToMax(2, 2000, 1)`.
  - `TestRulebook` (`rulebook.New()`, `b.Consts(t, ".")`, then sections): the fee per EV 0–14, `HitChance(ev,0)` per EV 0–14, `HitChance` for pushes 0–4 at EV 0/7/14, and `AverageCostToMax` for `bankAfter` 1 and 2 (10,000 runs, seed 1), plus the average cost of one EV point from EV 0 (fee ÷ first-push chance). Check the total is about 1.15M for `bankAfter=1`.
- [ ] **Step 2: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/upgrade`. Expected: FAIL (package empty).
- [ ] **Step 3: Implement** `rules.go`.
- [ ] **Step 4: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/upgrade -run TestRulebook -update` and then without `-update`. Expected: PASS. Read the golden: the bank-after-1 total is roughly 1.1–1.2M, and the bank-after-2 total is higher.
- [ ] **Step 5: Commit** `feat(upgrade): fee and odds rules with rulebook`.

### Task 4: "Card in an open trade" query

**Files:**
- Modify: `internal/trades/query.go`
- Test: `internal/trades/query_db_test.go` (or the package's existing `_db_test.go` file, following its `testDB` helper)

**Interfaces:**
- Produces: `func CardInOpenTrade(ctx context.Context, db *models.DB, playerID string, cardID uuid.UUID, now time.Time) (bool, error)`. Loads the player's trades with `Status == TradePending` that satisfy `IsOpen(t, now)`, as initiator and as receiver (two queries; ant has no OR or array-contains). True when `cardID.String()` is in `OfferCards` (player is initiator) or `ReceiveCards` (player is receiver).

- [ ] **Step 1: Write failing DB test** `TestCardInOpenTrade`: a pending, unexpired trade offering card A gives `true`. The same card in an expired or declined trade gives `false`. A card in neither list gives `false`. The receiver's card in `ReceiveCards` gives `true` for the receiver.
- [ ] **Step 2: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/trades -run CardInOpenTrade`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit** `feat(trades): ask whether a card is in an open trade`.

### Task 5: Upgrade engine (DB + auto-bank)

**Files:**
- Create: `internal/upgrade/engine.go`, `internal/upgrade/worker.go`, `internal/upgrade/engine_db_test.go`
- Modify: `internal/app/cleanup.go` (delete closed sessions older than 24h in `cleanupWorker.Work`)

**Interfaces:**
- Consumes: Task 1 model, Task 3 `State.Push`/`Fee`/`EVCap`/`IdleTimeout`, Task 4 `trades.CardInOpenTrade`.
- Produces:
  - `type Engine struct` built by `func NewEngine(d *deps.Deps) *Engine`, with an unexported `rng func() *rand.Rand` (defaults to a crypto-seeded source, as `internal/pve/engine.go` seeds its fights) and `now func() time.Time` that tests replace.
  - `func (e *Engine) Start(ctx context.Context, playerID string, cardID uuid.UUID) (*models.CardUpgradeSession, error)`
  - `func (e *Engine) Push(ctx context.Context, playerID string, sessionID uuid.UUID) (*Outcome, error)`
  - `func (e *Engine) Bank(ctx context.Context, playerID string, sessionID uuid.UUID) (*Outcome, error)`
  - `func (e *Engine) Expire(ctx context.Context, sessionID uuid.UUID) error` (job entry; banks if still open and past `ExpiresAt`, otherwise no-op)
  - `type Outcome struct{ Session *models.CardUpgradeSession; Card *models.Card; Step upgrade.Step; Banked int; Expired bool }`. `Card` is nil when the card is no longer the player's. `Banked` is the EV actually added.
  - Errors: `ErrSessionOpen`, `ErrWrongPlayer`, `ErrSessionClosed`, `ErrCardUnavailable` (not owned, not `Available`, or in an open trade), `ErrCardMaxed`, `ErrNotEnoughLiens`.
  - `type AutoBankArgs struct{ SessionID uuid.UUID `json:"session_id"`; Pushes int `json:"pushes"` }` with `Kind() == "upgrade_auto_bank"`, `func RegisterWorkers(e *Engine)` (as `internal/pve/worker.go`; unique by args).

Behaviour (one transaction each, rows locked `ForUpdate()`):
- **Start:** lock the player, then refuse with `ErrSessionOpen` if the player has an open session. Lock the card: it must have `PlayerID == playerID` and `Available`, and must not be `CardInOpenTrade`, otherwise `ErrCardUnavailable`. If `EffortValue >= EVCap`, return `ErrCardMaxed`. Take `Fee(card.EffortValue)` with the guarded `Dec`, or return `ErrNotEnoughLiens`. Insert the session `{StartEV: card.EffortValue, Fee, Status: open, ExpiresAt: now+IdleTimeout}`. After commit, schedule `AutoBankArgs{id, 0}` at `ExpiresAt`.
- **Push:** lock the session by id. Return `ErrWrongPlayer` if it isn't this player's, and `ErrSessionClosed` if it isn't open. If `now > ExpiresAt`, bank and return `Outcome{Expired: true}`. Otherwise call `State.Push`. On `StepMiss`, set status missed. On `StepCapped`, bank. On `StepHit`, save the session, set `ExpiresAt = now+IdleTimeout` and schedule `AutoBankArgs{id, Pushes}`.
- **Bank (shared helper):** lock the card. If it's gone or `PlayerID != session.PlayerID`, add nothing (`Card` nil). Otherwise set `EffortValue = min(EVCap, EffortValue + Unbanked)`. Mark the session banked. `Banked` is the EV actually added.

- [ ] **Step 1: Write failing DB tests** (`testDB`/`newPlayer` helpers as in `internal/drops/drops_db_test.go`; force hits or misses by replacing `e.rng` with a seeded source picked by the test):
  - `TestStartTakesFeeAndOpensSession`: liens 10,000, card EV 0 → session open, liens 5,000.
  - `TestStartRefusals`: liens 4,999 gives `ErrNotEnoughLiens` with balance unchanged and no session. EV 15 gives `ErrCardMaxed`. `Available=false` gives `ErrCardUnavailable`. A card in a pending trade gives `ErrCardUnavailable`. A second Start gives `ErrSessionOpen`. Liens are unchanged in every refusal.
  - `TestPushHitThenBank`: two hits then Bank → card EV +2, `Banked==2`, status banked.
  - `TestMissKeepsStartEV`: card EV 4, hit then miss → card EV 4, status missed.
  - `TestCapAutoBanks`: card EV 14, hit → `StepCapped`, card EV 15.
  - `TestWrongPlayer`: another player's Push/Bank gives `ErrWrongPlayer`.
  - `TestDoubleBank`: two concurrent `Bank` calls (goroutines) → one succeeds, one `ErrSessionClosed`, EV added once.
  - `TestBankAfterCardMoved`: set the card's `PlayerID` to someone else mid-session, then Bank → `Card == nil`, the other player's card EV unchanged, status banked.
  - `TestPushAfterIdle`: advance `e.now` past `ExpiresAt`, then Push → `Expired`, unbanked applied, no roll.
  - `TestExpireNoopWhenActive`: `Expire` before `ExpiresAt` changes nothing.
  - `TestNoRefund`: start (fee 5,000), release the card (delete its row), then Bank → liens still reduced by 5,000, status banked.
  - `TestStaleButtons`: after a miss, Push and Bank on the same session id give `ErrSessionClosed` and change nothing. A second Start on the same card charges a new fee and returns a different session id.
  - `TestDefaultRNGIsUnseeded`: two `NewEngine` instances' default `rng()` sources produce different first `Float64()` values (guards against a fixed or time-truncated seed).
- [ ] **Step 2: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/upgrade -run 'Start|Push|Miss|Cap|WrongPlayer|DoubleBank|CardMoved|Idle|Expire|NoRefund|StaleButtons|RNG'`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement** `engine.go` and `worker.go`. Add the closed-session purge to `cleanup.go`.
- [ ] **Step 4: Run** the same command with `TEST_DATABASE_URL` set. Expected: PASS.
- [ ] **Step 5: Commit** `feat(upgrade): upgrade sessions with auto-bank`.

### Task 6: `/upgrade` command and the /info button

**Files:**
- Create: `internal/commands/inventory/upgrade/upgrade.go`, `render.go`, `render_test.go`
- Modify: `internal/commands/inventory/` command list (where `info.InfoCommand`/`remove.RemoveCommand` are assembled), `internal/commands/inventory/info/info.go`

**Interfaces:**
- Consumes: Task 5 `Engine`, `Outcome`, errors; Task 3 `Fee`, `HitChance`; `cardref.Find`/`cardref.Explain`; `internal/commands/ui`.
- Produces:
  - `func UpgradeCommand(d *deps.Deps) builder.Command` (Menu "Inventory", name `upgrade`, one required string option `card`: "Which card do you want to upgrade ? A number, or latest."). Its constructor builds the engine and calls `upgrade.RegisterWorkers` (constructors register workers once; see `RegisterRoutes`).
  - Button ids: `upgrade-card/{card_id}/start`, `upgrade-session/{session_id}/push`, `upgrade-session/{session_id}/bank` (none may start with `inventory/`; see the comment in `remove.go`).
  - `func StartView(c *models.Card) discord.MessageCreate`, `func SessionView(c *models.Card, s *models.CardUpgradeSession) discord.MessageUpdate`, `func EndView(c *models.Card, o *upgrade.Outcome) discord.MessageUpdate`.

Copy:
- Start: `⚒ {name} · Value {iv:.2f}% · EV {ev}/15`, `Entry fee: **{fee}**Ⱡ · First push: {pct}%`, button `Start ({fee} Ⱡ)`. At the cap: `This card's EV is maxed.` with no button.
- Session: `⚒ {name} · Value {iv:.2f}% · EV {startEV} (+{unbanked} unbanked)`, `Entry paid: {fee} Ⱡ · Next push: {pct}%`, buttons `[Push] [Bank]` (Bank disabled while unbanked is 0).
- Miss: `Missed! You lost {unbanked} unbanked EV. {name} stays at EV {startEV}.`
- Bank, or reaching the cap: `Banked +{banked} EV. {name} is now EV {ev}/15.` If `Card == nil`: `This card is no longer yours, nothing was banked.`
- Expired: `This session went idle and banked +{banked} EV.`
- Errors map to ephemeral messages: `ErrNotEnoughLiens` → "You don't have enough liens...", `ErrCardMaxed` → "This card's EV is maxed.", `ErrCardUnavailable` → "This card is listed, on a mission or in an open trade.", `ErrSessionOpen` → "Finish your current upgrade first.", `ErrWrongPlayer` → "This isn't your upgrade.", `ErrSessionClosed` → "This upgrade is over."

- [ ] **Step 1: Write failing render tests**: `StartView` for IV 71.23, EV 6 contains `EV 6/15`, `Entry fee: **14930**Ⱡ` (= `Fee(6)`), and the first-push percentage from `HitChance(6,0)` rounded to a whole number. A card at EV 15 has no components. `SessionView` with unbanked 0 has the Bank button disabled. `EndView` with a nil `Card` shows the "no longer yours" line.
- [ ] **Step 2: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/commands/inventory/upgrade`. Expected: FAIL.
- [ ] **Step 3: Implement** the command, handlers and views, and register the command with the inventory commands. In `/info`, add an action row with an `Upgrade` button (`upgrade-card/{card_id}/start`) when the shown card belongs to the caller. Pressing it replies with `StartView` (ephemeral), whose Start button calls `Engine.Start`.
- [ ] **Step 4: Run** `GOTMPDIR=~/.cache/go-tmp go test ./internal/commands/...` (includes `TestCommandsAreValid`). Expected: PASS.
- [ ] **Step 5: Manual check on a dev bot**: `/upgrade latest` → Start → Push until a miss or a Bank. Balance and `/info` reflect it. A second user pressing the buttons is refused.
- [ ] **Step 6: Commit** `feat(upgrade): /upgrade minigame and /info button`.

### Task 7: EV on the web, Activity and `/compare`

**Files:**
- Modify: `internal/commands/inventory/compare/compare.go:134` (add `EV` row after Value via `marked`)
- Modify: `web/views/views.go:86,105` (`EffortValue int \`json:"effort_value,omitzero"\``)
- Modify: `web/activity/cards.go` (`activityCard.EV int \`json:"ev"\``, set in `cardView`)
- Modify: `design/core/src/lib/components/GameCard.svelte` (`ev?: number` prop; render `IV {ivText}% · EV +{ev}` when `ev > 0`)
- Modify: `www/src/lib/card.ts` (`effort_value?: number`), `www/src/lib/activity/api.ts` (`ev: number`), `www/src/lib/collection/Collection.svelte:108`, `www/src/routes/+page.svelte:138,152`, and every `GameCard` caller passing `iv={formatIv(...individual_value)}` (market listings/auctions, trade card, CardPicker, OfferView) also passes `ev={...effort_value}`
- Test: `web/activity/*_test.go` (existing card view test if present, otherwise a new `TestCardViewCarriesEV`), `internal/commands/inventory/compare` tests if present

**Interfaces:**
- Consumes: `models.Card.EffortValue` (Task 1).

- [ ] **Step 1: Write the failing Go test** `TestCardViewCarriesEV`: `cardView(&models.Card{EffortValue: 6, ...}, 1, false).EV == 6`, and the views card JSON contains `"effort_value":6`.
- [ ] **Step 2: Run** `GOTMPDIR=~/.cache/go-tmp go test ./web/... -run CarriesEV`. Expected: FAIL.
- [ ] **Step 3: Implement** the Go fields and the compare row, then the Svelte changes.
- [ ] **Step 4: Run** `GOTMPDIR=~/.cache/go-tmp go test ./web/... ./internal/commands/inventory/...`, `npm run check -w www`, `npm run build -w www`, and the design package's check script. Expected: all pass. In the dev Activity, the collection shows `IV x% · EV +n` for an upgraded card and nothing extra for EV 0.
- [ ] **Step 5: Commit** `feat(upgrade): show EV on the site, Activity and /compare`.

### Finish

- [ ] `task rules` is clean, `task db-check` passes, `GOTMPDIR=~/.cache/go-tmp go test ./...` passes (with `TEST_DATABASE_URL`).
- [ ] Comment on #134 with the link to the spec and a note that the sink shipped (after the owner merges).

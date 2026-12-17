# EV upgrade in the Activity — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move the /upgrade minigame into the Activity as an animated "Forge" screen with a tutorial and sounds, and make EV a random decimal.

**Architecture:** EV is stored as integer hundredths (centi-EV) in the existing columns; `internal/upgrade` rolls a decimal gain per hit. The Activity API (`web/activity/upgrade.go`) exposes state/start/push/bank over the existing engine; `/upgrade` and `/info` launch the Activity on the card via a new `upgrade` launch kind. The Svelte Forge screen animates the server's answers.

**Tech Stack:** Go (disgo, ant ORM, goose, River, huma), Svelte 5 / SvelteKit (`www`), `@rwby/design-core`.

**Spec:** `docs/superpowers/specs/2026-12-17-ev-activity-design.md` (and the earlier `2026-12-17-ev-upgrade-design.md`).

## Global Constraints

- Centi-EV everywhere server-side: `Card.EffortValue`, `CardUpgradeSession.StartEV`, `CardUpgradeSession.Unbanked` hold hundredths. `EVCap = 1500`. Wire JSON carries decimal EV (`centi/100`).
- Fee: `round10(5000 × 1.12^(centi/100))` Ⱡ → `int64(math.Round(5000*math.Pow(1.12, float64(centi)/100)/10)) * 10`.
- Hit chance unchanged in shape: `0.55 × 0.7^push × (1 − 0.04 × ev)`, ev = (start+unbanked)/100 as a float.
- Gain per hit (centi): `round(100 × uniform(0.50, 2.00) × max(0.20, 1 − ev/20))`, minimum 1, clipped so start+unbanked ≤ 1500. ev = (start+unbanked)/100 before the hit.
- "Big" gain (for the legendary sound): the roll's uniform factor ≥ 1.625 (top quarter of 0.50–2.00).
- Idle auto-bank 10 minutes, one open session per player, no refunds, price pinned by the centi-EV the screen showed — unchanged.
- Display: two decimals, `EV +6.43`; hide when EV is 0.
- No client-side rolls; the client only animates server answers.
- Sounds: existing ids only (`coins`, `clash`, `accent-rare`, `accent-legendary`, `hurt`, `down`, `jingle`); groups `combat` and `boxes`.
- Tutorial copy (verbatim, 4 steps) and localStorage key `rwby.coach.forge.v1` as in the spec.
- Go: prefix with `GOTMPDIR=$HOME/.cache/go-tmp GOFLAGS=-p=2 GOMAXPROCS=4 nice -n 10`. DB tests on a fresh database every run. `internal/*` must not import `web/*`. Svelte imports in www use `#lib/…`.
- Menu screens reuse `www/src/lib/activity/Screen.svelte` and `screen.css` classes.

## Review Focus

1. A player with an open session on card A opens the Forge on card B → screen shows "you have a session on A" with a Go-to button, never a Start that 409s silently. (Task 4 test on `state`.)
2. Double-click Push while a request is in flight → only one request sent; buttons disabled while busy. (Task 5 manual/Playwright check.)
3. Session auto-banked by the worker while the screen is open → next Push gets `expired`, screen shows the banked result and refreshes. (Task 4 test.)
4. Existing integer EV values survive the migration (EV 3 → 3.00, open session start 2/unbanked 1 → 200/100). (Task 1 migration test.)
5. Start with a stale `evCenti` (card EV changed in another tab) → 409 with the price-changed message, no fee taken. (Task 4 test.)

---

### Task 1: Decimal EV rules, models and migration

**Files:**
- Modify: `internal/upgrade/rules.go`, `internal/upgrade/rules_test.go`, `internal/upgrade/testdata/rules.golden`, `internal/upgrade/engine.go`, `internal/upgrade/engine_db_test.go`
- Modify: `internal/models/models.go` (doc comments), `internal/models/card.go`, models golden if any
- Create: `internal/models/migrations/00025_ev_hundredths.up.sql` (hand-written data migration; no schema change, so the snapshot stays)
- Modify: `internal/commands/inventory/upgrade/render.go` only as needed to compile (it is deleted in Task 3)

**Interfaces:**
- Produces:
  - `const EVCap = 1500`, `FeeBase = 5000`, `FeeGrowth = 1.12`, `GainMin = 0.50`, `GainMax = 2.00`, `GainFalloff = 20.0`, `GainFloor = 0.20`, `BigGain = 1.625` in `internal/upgrade`.
  - `func Fee(centi int) int64`
  - `func HitChance(centi, push int) float64`
  - `func Gain(rng *rand.Rand, centi int) (gain int, big bool)` — centi is start+unbanked before the hit.
  - `State.Push(rng) (State, Step, Roll)` where `type Roll struct{ Gained int; Big bool }`.
  - `Outcome` gains `Gained int`, `Big bool` (zero on miss/bank); `Banked`, `Lost` are centi.
  - `func (c *Card) EV() float64` = `float64(c.EffortValue)/100`; `EffectiveIV()` = `IndividualValue + EV()`; `FormatEV(centi int) string` in `internal/models` returning `"6.43"`.
  - `AverageCostToMax(bankAfter, runs int, seed int64) float64` unchanged signature.

- [ ] **Step 1: Write failing tests** in `rules_test.go`:
  - `TestFeeCenti`: `Fee(0)==5000`, `Fee(100)==5600`, `Fee(1499)` ≈ 27,330 (assert `== int64(math.Round(5000*math.Pow(1.12,14.99)/10))*10`), every fee divisible by 10.
  - `TestGainRange`: for 10,000 seeded rolls at centi 0 every gain ∈ [50,200]; at centi 1400 every gain ∈ [15,60] (factor max(0.2,1−14/20)=0.3); at 1499 gain ≥ 1; `big` true iff factor ≥ 1.625 (check by recomputing).
  - `TestPushClipsAtCap`: State{StartEV:1490} hit → Unbanked ≤ 10 and Step==StepCapped.
  - Golden: update `rules_test.go` to print fees at EV 0,1,…,14 (centi 0,100,…), gain ranges at EV 0/7/14, and the cost-to-max lines; accept with `task rules-update`. Expect bank-after-every-hit ≈ 1.16M Ⱡ (1.05–1.27M is acceptable; outside it, stop and report).
- [ ] **Step 2:** run `go test ./internal/upgrade/ -run 'TestFee|TestGain|TestPush'` → FAIL.
- [ ] **Step 3:** implement rules; engine `Push` uses `State.Push`'s roll and fills `Outcome.Gained/Big`; `bankTx` clips at 1500; `StartAt(ctx, player, card, expectedCenti int)` compares centi.
- [ ] **Step 4:** migration `00025_ev_hundredths.up.sql` (match the existing goose header style of 00024):
  ```sql
  UPDATE "cards" SET "effort_value" = "effort_value" * 100;
  UPDATE "card_upgrade_sessions" SET "start_ev" = "start_ev" * 100, "unbanked" = "unbanked" * 100;
  ```
  Test `TestEVHundredthsMigration` (DB, in internal/models or wherever migration tests live; if none exist, add to `engine_db_test.go` setup an assertion that a card inserted with EffortValue 300 renders `EV +3.00`). Run `task db-check` → OK.
- [ ] **Step 5:** Go display: `card.go` `" · EV +%s"` with `FormatEV`; `compare.go` EV row with `FormatEV` (compare as ints); `web/views/views.go` `EffortValue float64 json:"effort_value,omitzero"` = `c.EV()`; `web/activity/cards.go` `EV float64` = `c.EV()`. Update affected goldens/tests (`task rules`, models golden "effective value of IV 98 EV 15: 113.00%" stays true with 1500 centi).
- [ ] **Step 6:** engine DB tests updated to centi (fees, gains via a fixed rng); full `go test ./internal/upgrade/ ./internal/models/ ./internal/commands/... ./web/...` on a fresh DB → PASS; `task rules` clean.
- [ ] **Step 7:** commit `feat(upgrade): decimal EV with shrinking random gains`.

### Task 2: Decimal EV display on the site and Activity

**Files:** `design/core/src/lib/components/GameCard.svelte`, `www/src/lib/collection/Collection.svelte`, and any www spot that prints `ev` (from Task 1's grep: TradeCard, OfferView, CardPicker, market listing/auction cards and modals, `+page.svelte` samples).

**Interfaces:** Consumes decimal `ev` / `effort_value` numbers from JSON.
- Produces: `formatEv(ev: number): string` in `design/core/src/lib/` exported from the package index → `"6.43"` (two decimals).

- [ ] **Step 1:** test `design/core/tests/ev.test.ts`: `formatEv(6.4)==='6.40'`, `formatEv(0.05)==='0.05'`, `formatEv(15)==='15.00'`.
- [ ] **Step 2:** implement; GameCard shows `IV x% · EV +{formatEv(ev)}` when ev > 0; Collection the same.
- [ ] **Step 3:** `npm run check` in www (0 errors) and design/core tests pass; `npm run build -w www` ok.
- [ ] **Step 4:** commit `feat(www): show decimal EV`.

### Task 3: Upgrade Activity API, launch kind, chat side becomes a launcher

**Files:**
- Create: `web/activity/upgrade.go`, `web/activity/upgrade_test.go`
- Modify: `web/activity/handler.go` (register; build `upgrade.NewEngine(d)` once in `NewHandler`, do NOT call `RegisterWorkers` here)
- Modify: `internal/models/models.go` (`LaunchUpgrade = "upgrade"`, add to `GameLaunches`)
- Modify: `internal/commands/inventory/upgrade/upgrade.go` (slash command launches; keeps `upgrade.RegisterWorkers(engine)` in its constructor because the bot process runs the job workers), delete `render.go`, `render_test.go`; `internal/commands/inventory/info/info.go` Upgrade button → a launch button route.
- Modify: `www/src/lib/activity/launch.ts` (+ test): `GameLaunch.kind` gains `'upgrade'`; `launchView` returns `'upgrade'` for it.

**Interfaces:**
- Produces (HTTP, JSON camelCase, all authed, player = session player):
  - `GET /apis/activity/upgrade/{card}` → `UpgradeState`
  - `POST /apis/activity/upgrade/{card}/start` body `{ "evCenti": int }` → `UpgradeState`
  - `POST /apis/activity/upgrade/session/{id}/push` → `{ "step": "hit"|"miss"|"capped"|"expired", "gained": number, "big": bool, "lost": number, "banked": number, "state": UpgradeState }`
  - `POST /apis/activity/upgrade/session/{id}/bank` → `{ "banked": number, "state": UpgradeState }`
  - `UpgradeState = { card: OwnedCard, evCenti: int, cap: 15, fee: int, firstOdds: number, liens: int, refusal: string|null, statsNow: Stats, statsBanked: Stats|null, session: { id, cardId, cardName, startEv: number, unbanked: number, pushes: int, nextOdds: number, fee: int, expiresAt: string } | null }` (EV numbers decimal; `OwnedCard`/`Stats` as `web/activity/cards.go` `cardView`). `session` is the player's open session on ANY card. `refusal` explains why Start is impossible (maxed, not enough liens, card unavailable / in trade) using the existing chat copy.
  - Errors: engine errors → 409 (`ErrSessionOpen`, `ErrPriceChanged`, `ErrSessionClosed`, `ErrCardMaxed`, `ErrNotEnoughLiens`, `ErrCardUnavailable`), 403 `ErrWrongPlayer`, 404 card not the player's; body message = the chat refusal copy.
  - Launch: `/upgrade card:X` → `activities.Launch(..., models.ActivityLaunch{Kind: models.LaunchUpgrade, GameID: &card.ID})`; `/info` button route `/upgrade-card/{card_id}/launch` does the same after `ui.OwnsMenu`.
- [ ] **Step 1:** tests in `upgrade_test.go` (fresh DB; mirror `home_test.go` setup): state of a fresh card (fee 5000, refusal null, session null); start with right evCenti → session present, liens −5000; start with stale evCenti → 409 and liens unchanged; push with a forced-hit engine rng → step hit, gained>0, state.session.unbanked==gained/100; bank → card EV increased; state for card B while session open on A → `session.cardId == A`; push on an expired session (set ExpiresAt in the past) → step `expired`, banked = unbanked; another player's session → 403. Give the handler an option to inject the engine's rng/now for tests (unexported field set in `_test.go` via an `Option`).
- [ ] **Step 2:** run → FAIL. **Step 3:** implement. **Step 4:** `go test ./web/activity/ ./internal/commands/... ./internal/upgrade/` fresh DB → PASS; `launch.test.ts` passes (`npm test -w www` or vitest per repo).
- [ ] **Step 5:** commit `feat(activity): upgrade API and launch; /upgrade opens the Activity`.

### Task 4: The Forge screen

**Files:**
- Create: `www/src/lib/forge/Forge.svelte`, `www/src/lib/forge/forge.ts` (pure helpers + tests `forge.test.ts`), `www/src/lib/forge/api.ts` (or extend `activity/api.ts`)
- Modify: `www/src/routes/activity/+page.svelte` (`'upgrade'` view with `upgradeCardId`; landing from launch), `www/src/lib/collection/Collection.svelte` (Upgrade button in the card panel → opens the Forge on that card), dev preview route `www/src/routes/activity/forge-preview/+page.svelte` mirroring `home-preview` (fake data, `?scene=fresh|session|maxed|other`), only in dev.

**Interfaces:** Consumes Task 3's endpoints and `launchView` `'upgrade'`. Produces `Forge` props `{ cardId: string; onLeave: () => void; onOpenCard: (id: string) => void }`.

- [ ] **Step 1:** `forge.test.ts`: `countdown(expiresAt, now)` → `"9:12"`, clamps at `"0:00"`; `startLabel(fee)` → `"Start · 7,200 Ⱡ"`; `oddsPct(0.214)` → `"21%"`; `soundFor(result)` → `['clash','accent-rare']` on hit, `['clash','accent-legendary']` on big hit, `['clash','hurt','down']` on miss, `['jingle']` on bank/capped.
- [ ] **Step 2:** implement the Forge per the spec's sketch on `Screen.svelte`: header line, embers pile (one per hit this session), hammer + anvil + card (card art as Collection shows it), unbanked / next odds / auto-bank countdown line, stats now → if banked line, Start or Push+Bank buttons, refusal text, other-session notice with "Go to it" (`onOpenCard`). Hammer swing starts on click; result animation (sparks, floating `+0.84`, red shake + falling embers, sink-in on bank) plays when the answer arrives; buttons disabled while a request is in flight. `prefers-reduced-motion`: no shake, short fades. Sounds via `#lib/sound` loading groups `combat`,`boxes`. Use design tokens (`--ra-*`), not hex.
- [ ] **Step 3:** wire the view + Collection button + launch landing; `npm run check` 0 errors; `npm run build -w www`; vitest passes.
- [ ] **Step 4:** commit `feat(activity): the Forge upgrade screen`.

### Task 5: First-time tutorial

**Files:** `www/src/lib/forge/coach.ts` (+ test), `www/src/lib/forge/ForgeCoach.svelte`, `Forge.svelte`.

- [ ] **Step 1:** test: `forgeSteps()` returns the 4 spec strings verbatim; `seen()`/`markSeen()` use `rwby.coach.forge.v1` and survive a throwing localStorage (return false / no throw).
- [ ] **Step 2:** implement: overlay card with step text, Next / Skip, step dots; shown on first open when not seen; `?` in the Screen header reopens it from step 1. Reuse arena `CoachCard` styling if it fits.
- [ ] **Step 3:** check/build/tests pass; commit `feat(activity): Forge tutorial`.

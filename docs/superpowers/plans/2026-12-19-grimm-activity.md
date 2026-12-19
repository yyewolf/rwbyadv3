# Grimm fights in the Activity Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Solo `/grimm` fights play on the Activity's duel screen through the live hub; the Discord picker goes.

**Architecture:** A second `live.DuelSource` over `pve.Engine` feeds the existing duel room under `mode=grimm`. The duels view builders are generalised so both sources emit identical JSON. `Duel.svelte` gains a `kind` prop; Home and `/grimm` start fights and launch the Activity.

**Tech Stack:** Go (ant ORM, River, gorilla/websocket, huma), SvelteKit 5 runes, `@rwby/design-core`.

**Spec:** `docs/superpowers/specs/2026-12-19-grimm-activity-design.md`

## Global Constraints

- Branch `feat/grimm-activity`. Commits conventional, lowercase, no dashes in copy (`feat(grimm): ...`).
- Go: `go test -p 1 ./...`, `go vet -p 1 ./...`, `go build -p 1 ./...` (never without `-p 1`: the box OOMs). DB tests need `TEST_DATABASE_URL='postgres://rtyop:123456@127.0.0.1:5432/rwby?sslmode=disable'`.
- Import paths: copy the module prefix from a sibling file's import block, never from tool output (the owner name is redacted there).
- www: `npm run test -w www`, `npm run check -w www`, `npx prettier --write <touched files>`.
- UI uses `--ra-*` tokens and `@rwby/design-core` components only, no raw colors; respects `prefers-reduced-motion`.
- Code comments explain intent in prose. No em or en dashes in comments, copy or docs.
- Rulebook goldens (`TestRulebook`) must not change. A golden diff is a bug.
- No migration. `pve_fights.channel_id` and `message_id` stay.
- Close codes reused: 4013 `no_duel`, 4014 `duel_over`.

## Review Focus

1. A player with an active **arena** PvE row (`PveKindArena`, status active) must not get it as their Grimm fight: every "open solo fight" lookup filters `Kind = solo`. Tests in Task 2.
2. A pick after the fight finished (double tap, timeout raced the pick) answers the friendly "This fight is over." and the room still sends `end`. Test in Task 3.
3. `{t:"flee"}` during a reveal, or twice, is harmless: second flee is a no-op, the room ends once. Test in Task 3.
4. Reconnect after the fight ended within the end screen window gets `state` then `end` (no notes after a restart). Test in Task 3.
5. Home "Fight a Grimm" while a fight is already active resumes it rather than erroring. Test in Task 4 (endpoint) and Task 2 (`StartSolo`).

## Rulings baked into this plan

- `end.winner`: `win` 0, `loss` 1, `draw`/`fled`/`timeout` -1. The screen titles Grimm endings from `reason`: Victory, Defeat, Draw, Fled, Timed out.
- `pve.Engine.Flee` only flees **solo** fights (it used to grab any active row, arena included).
- `Start` keeps refusing when any active row exists (arena included): unchanged behaviour.
- `HubOptions.Grimm` is a `GrimmSource` (a `DuelSource` plus `RewardsLeft`) so the state endpoint needs no new store method.

---

### Task 1: Generalise the duel view builders

**Files:**
- Modify: `internal/duels/view.go`
- Test: `internal/duels/view_test.go`

**Interfaces:**
- Produces (exported, used by Task 3):
  - `type ViewInput struct { Fighters []models.DuelFighter; Turn int; Deadline time.Time; Status string; Side int; Locked [2]bool; Watching int }`
  - `func StateMessageOf(in ViewInput, f *duel.Fight) []byte` builds the `state` JSON; choices only when `in.Side >= 0 && in.Status == "active"`.
  - `func EndMessageOf(winner int, reason string, notes []string, r Recap) []byte`
  - `func ReplayFighters(lib *duel.Library, fighters []models.DuelFighter, seed int64, choices []models.DuelChoices) (*TurnLog, error)` (`Replay` calls it).
  - `StateMessage` and `EndMessage` keep their signatures and delegate.

- [ ] **Step 1: Pin today's bytes.** Add `TestStateMessageBytesStable` and `TestEndMessageBytesStable` in `view_test.go`: build a duel with the existing test helpers, render `StateMessage` for a fighter and a spectator and `EndMessage` with notes, and compare to string literals captured by running the current code once (paste the literal output into the test). Run `go test -p 1 ./internal/duels -run 'BytesStable'`: PASS on the unchanged code.
- [ ] **Step 2: Refactor** `view.go` so `StateMessage`/`EndMessage`/`Replay` delegate to the new functions. `fighterOf` and `choicesOf` take `[]models.DuelFighter` instead of `*models.Duel`.
- [ ] **Step 3: Verify** `go test -p 1 ./internal/duels ./internal/live`: PASS, byte tests unchanged.
- [ ] **Step 4: Commit** `refactor(duels): view builders take fighters, not a duel row`.

### Task 2: PvE engine: solo start, open, rewards left, render removal

**Files:**
- Modify: `internal/pve/engine.go`, `internal/pve/state.go`, `internal/pve/rewards.go`
- Create: `internal/pve/solo.go`
- Delete: `internal/pve/render.go`, `internal/pve/render_test.go`
- Modify: `internal/commands/grimm/command.go`, `internal/commands/grimm/components.go` (only enough to compile: drop `SetRenderer` wiring, `ChooseRow`/`PickRow` users and the Choose/Pick routes; Task 5 reshapes the command)
- Test: `internal/pve/engine_db_test.go`, `internal/pve/state_test.go`

**Interfaces:**
- Produces:
  - `var ErrNoGrimm = errors.New("pve: no Grimm roam the world yet")`
  - `func (e *Engine) StartSolo(ctx context.Context, playerID string) (f *models.PveFight, resumed bool, err error)` returns the active solo fight when one exists, else rolls a Grimm (uniform over `cards.CardTypeGrimm` cards) at `GrimmLevel(selectedCard.Level, rng)` and calls `Start(..., models.PveKindSolo, nil, ...)`. Errors: `ErrNoSelectedCard`, `ErrCardUnavailable`, `ErrNotOpen` (another active row, e.g. arena), `ErrNoGrimm`.
  - `func (e *Engine) OpenSolo(ctx context.Context, playerID string) (*models.PveFight, error)` nil when none; filters `Kind = solo`, `Status = active`.
  - `func (e *Engine) Load(ctx context.Context, id uuid.UUID) (*models.PveFight, error)`
  - `func (e *Engine) Library() *duel.Library`
  - `func (e *Engine) RewardsLeft(ctx context.Context, playerID string) (int, error)` = `max(0, MaxRewardsPerDay - GrimmRewardedToday)`; a player without a limits row has `MaxRewardsPerDay`.
  - `func Friendly(err error) string`: the grimm friendly map moved from `commands/grimm` (same copy), exported for Tasks 3 and 5.
  - `Flee` now only flees solo fights.
  - Removed: `Renderer`, `SetRenderer`, `update`, everything in `render.go`. `Flee`/`TurnTimeout` no longer render.

- [ ] **Step 1: Failing DB tests** in `engine_db_test.go`: `TestStartSoloStartsAndResumes` (first call `resumed=false`, Grimm on side 1 is a grimm card; second call same id, `resumed=true`), `TestStartSoloNoCard` (`ErrNoSelectedCard`), `TestOpenSoloIgnoresArenaRows` (an active `PveKindArena` row: `OpenSolo` nil), `TestFleeIgnoresArenaRows` (arena row stays active), `TestRewardsLeft` (no limits row 10; `GrimmRewardedToday=3` gives 7; 12 gives 0). Run with `TEST_DATABASE_URL`: FAIL (undefined).
- [ ] **Step 2: Implement** in `solo.go` (move `randomGrimm` there), `Friendly` next to it, `OpenSolo` via a `openSoloInTx` in `state.go`. Delete render files, strip renderer calls.
- [ ] **Step 3: Make `commands/grimm` compile** by removing Choose/Pick and their routes and the `SetRenderer` call; `Fight`/`Status` may temporarily reply with an ephemeral "Open the Activity" line (Task 5 replaces it).
- [ ] **Step 4: Verify** `go build -p 1 ./... && go test -p 1 ./internal/pve/... ./internal/commands/...` with the DB URL: PASS. `go test -p 1 ./... -run TestRulebook`: no diff.
- [ ] **Step 5: Commit** `feat(pve): start or resume a solo fight, drop the discord renderer`.

### Task 3: Hub: grimm source, mode=grimm, flee, state endpoint, wiring

**Files:**
- Create: `internal/live/grimm_source.go`, `internal/live/grimm_source_test.go`, `internal/live/grimm_source_db_test.go`
- Modify: `internal/live/hub.go`, `internal/live/duel_room.go`, `internal/live/duel_source.go`, `internal/app/app.go`
- Test: `internal/live/duel_room_test.go` (new grimm cases)

**Interfaces:**
- Consumes: Task 1 `ViewInput`, `StateMessageOf`, `EndMessageOf`, `ReplayFighters`, `RecapOf`, `TurnMessage`; Task 2 `OpenSolo`, `Load`, `Library`, `Pick`, `Flee`, `RewardsLeft`, `Friendly`.
- Produces:
  - In `duel_source.go`: `type GrimmSource interface { DuelSource; Flee(ctx context.Context, id uuid.UUID, playerID string) error; RewardsLeft(ctx context.Context, playerID string) (int, error) }`
  - `func NewGrimmSource(e *pve.Engine) GrimmSource`
  - `HubOptions.Grimm GrimmSource`
  - State JSON gains `"grimm": {"id": string} | null` and `"grimmRewardsLeft": int`.
- Source behaviour (spec section 2): `Find` ignores `duelID`, uses `OpenSolo`, `ErrNoDuel` when nil. `Side` 0 for `f.PlayerID`, else -1. `Version` `fmt.Sprintf("%d:%s:%d", len(choices), status, missed)`. `Messages` uses `ViewInput{Turn: len+1, Deadline: TurnDeadline, Status: string(f.Status) /* active|finished */, Locked: [2]bool{}, Watching: 0}`; `end` only when finished, winner per the plan's ruling, reason `string(*f.Result)`, notes from an in-memory map of fight id to `{notes []string; at time.Time}` (mutex) filled by `Pick` when `out.Finished`; each write drops entries older than 10 minutes, so the map stays bounded and reconnects inside the end screen still get the notes. `Pick` passes `len(f.Choices.V)+1` as the turn; errors through `pve.Friendly`, else "Something went wrong with that move." `ChannelDuels` returns an empty slice.
- Room: `duelRoom` gets `src DuelSource` from the caller; `getDuelRoom(key string, id uuid.UUID, src DuelSource)`; keys `duel:<id>` and `grimm:<id>`. `input` also accepts `{t:"flee"}` when `src` is a `GrimmSource` and the sender is side 0: calls `Flee`, then `poll()`. Refused flee pushes `{t:"err", m}`.
- `serveWS`: `mode=grimm` → `serveGrimm`, closing 4013 when `h.grimm == nil` or `ErrNoDuel`.
- `serveState`: when `h.grimm != nil`, fill `grimm` via `Find(ctx, playerID, "")` and `grimmRewardsLeft` via `RewardsLeft`.
- App: build the pve engine where the hub is built when the bot module did not (`pve.Current()` first, else `pve.NewEngine`), and set `hubOptions.Grimm = live.NewGrimmSource(...)`.

- [ ] **Step 1: Failing unit tests** in `grimm_source_test.go` with a fake `GrimmSource` added to `duel_room_test.go`'s fakes: `TestGrimmJoinAsFighter` (welcome side 0 then state), `TestGrimmNoFightCloses4013`, `TestGrimmPickRelaysAndPolls`, `TestGrimmFleeEndsRoomOnce` (two flees: one `end`, room closes 4014 after end screen), `TestDuelRoomIgnoresFlee` (duel source, `{t:"flee"}` no effect), `TestGrimmPickAfterFinishGetsFriendlyError` (Review Focus 2), `TestGrimmReconnectAfterEnd` (Review Focus 4), `TestStateIncludesGrimm` (`grimm.id` and `grimmRewardsLeft`).
- [ ] **Step 2: Failing DB test** `grimm_source_db_test.go`: real engine, `StartSolo`, `Messages` for the player: `fighters[1].card` is a grimm card, `locked` `[false,false]`, `choices` non-empty, `watching` 0; play picks until finished (loop with first legal choice, cap 60 turns); `end.winner` matches `Result` mapping and `notes` non-empty on a rewarded win.
- [ ] **Step 3: Implement.** Run `go test -p 1 ./internal/live/... ./internal/app/...` with the DB URL: PASS. `go vet -p 1 ./internal/live/...` clean.
- [ ] **Step 4: Commit** `feat(live): grimm fights in the duel room`.

### Task 4: Activity API: start a Grimm fight

**Files:**
- Create: `web/activity/grimm.go`, `web/activity/grimm_test.go`
- Modify: `web/activity/handler.go` (register next to `registerDungeon`)

**Interfaces:**
- Consumes: `pve.Current()`, `StartSolo`, `Friendly`.
- Produces: `POST /apis/activity/grimm` (huma, `huma.Post(g, "/grimm", ...)`, authed), body `{}`; answers `{"id": string, "resumed": bool}`. `pve.Current() == nil` → `refused("The fights are not ready yet.")`. `ErrNoSelectedCard` → `refused("Pick a card first: a fight uses your selected card.")`; `ErrCardUnavailable`, `ErrNotOpen`, `ErrNoGrimm` → `refused(pve.Friendly(err))`; other errors → `api.InternalError("could not start the fight")`.

- [ ] **Step 1: Failing tests** (follow `handler_test.go`'s DB harness): `TestStartGrimm` (200, id set, `resumed` false), `TestStartGrimmResumes` (second call same id, true; Review Focus 5), `TestStartGrimmNoCard` (409 with the copy above).
- [ ] **Step 2: Implement**, run `go test -p 1 ./web/...` with the DB URL: PASS.
- [ ] **Step 3: Commit** `feat(activity): start a grimm fight from home`.

### Task 5: Discord: /grimm launches the Activity

**Files:**
- Modify: `internal/models/models.go` (`LaunchGrimm = "grimm"`, added to `GameLaunches`), `internal/commands/grimm/command.go`, `internal/commands/grimm/components.go`, `web/activity/handler.go` (doc comment of `gameLaunch` lists grimm)
- Test: `web/activity/handler_test.go` (launch of kind grimm is returned)

**Interfaces:**
- Consumes: `StartSolo`, `OpenSolo`, `Friendly`, `activities.Launch`.
- `/grimm fight`: `StartSolo`, refusals ephemeral via `Friendly`, then `activities.Launch(event.Ctx, event.Client().Rest, cmd.deps.DB, cmd.deps.Monitor, event.ApplicationCommandInteraction, models.ActivityLaunch{Kind: models.LaunchGrimm, GameID: &f.ID})`.
- `/grimm status`: `OpenSolo`; nil keeps "You have no fight in progress."; else the same launch.
- `/grimm flee`: unchanged copy; uses `OpenSolo` for the "no active fight" check.
- `components.go` keeps only `ArenaJoin`.

- [ ] **Step 1: Failing test** `TestLaunchGrimmIsAGameLaunch`: insert an `ActivityLaunch{Kind: LaunchGrimm}` and read it through the `/launch` endpoint: kind `grimm`, id matches.
- [ ] **Step 2: Implement**, `go build -p 1 ./... && go test -p 1 ./web/activity/... ./internal/commands/...`: PASS.
- [ ] **Step 3: Commit** `feat(grimm): /grimm fight and status launch the activity`.

### Task 6: www plumbing: types, feed, launch, page, Home

**Files:**
- Modify: `www/src/lib/duel/types.ts`, `www/src/lib/duel/feed.ts`, `www/src/lib/activity/launch.ts`, `www/src/lib/activity/launch.test.ts`, `www/src/lib/activity/api.ts`, `www/src/lib/activity/Home.svelte`, `www/src/routes/activity/+page.svelte`, `www/src/routes/activity/home-preview/+page.svelte` (new props)

**Interfaces:**
- `DuelFeed` gains optional `flee?(): void`. `export type FightKind = 'duel' | 'grimm'`.
- `netFeed(session, opts: { mode: FightKind; duelId?: string })`; sends `{t:'flee'}` from `flee()`. Update the one caller.
- `GameLaunch.kind` and the views returned by `launchView`/`landingView` gain `'grimm'`. `launchView` returns `'grimm'` when `state.grimm?.id === launch.id`. `landingView` order: launched, `state.duel` → `'duel'`, `state.grimm` → `'grimm'`, `'home'`. Both now take `grimm: { id: string } | null` in `state`.
- `api.ts`: `export const startGrimm = () => run(post<{ id: string; resumed: boolean }>(\`${BASE}/grimm\`, {}, quiet))`.
- Home props: `grimm: { id: string } | null`, `grimmRewardsLeft: number`. `HomeTarget` gains `{ kind: 'grimm' }` and `{ kind: 'grimm-start' }`. Resume row title "Your Grimm fight", button "Resume" (`grimm`). Action "Fight a Grimm", disabled without card, badge `grimmRewardsLeft`; at 0 the subtitle reads "No rewards left today" (`grimm-start`). Placement and styling mirror the dungeon run row and action.
- Page: `View` gains `'grimm'`; `go('grimm-start')` calls `startGrimm()` then `view = 'grimm'`, refusal shown like `runError` (rename to `startError` shared by both); renders `<Duel {session} kind="grimm" onLeave={goHome} />`.
- `Duel.svelte` (this task only): declare `kind?: FightKind` (default `'duel'`) and pass it to `netFeed`. Task 7 does the visible Grimm mode.

- [ ] **Step 1: Failing tests** in `launch.test.ts`: grimm launch matching `state.grimm` → `'grimm'`; stale grimm launch → falls through; landing with `duel` and `grimm` both set → `'duel'`; with only `grimm` → `'grimm'`. `npm run test -w www`: FAIL.
- [ ] **Step 2: Implement**, `npm run test -w www && npm run check -w www`: PASS; prettier the touched files.
- [ ] **Step 3: Commit** `feat(activity): grimm fights from home and launches`.

### Task 7: Duel screen Grimm mode and preview scenes

**Files:**
- Modify: `www/src/lib/duel/Duel.svelte`, `www/src/routes/activity/duel-preview/+page.svelte`
- Test: screenshots under the scratch dir; `npm run check -w www`

**Interfaces:**
- Consumes: Task 6 `kind` prop and `feed.flee`.
- Grimm mode (`kind === 'grimm'`):
  - Header label `Grimm fight` before the first state, then `Turn N` as today; no watching count.
  - `logText`: never "waiting for your opponent"; idle text `Turn N: choose your move`; before state `Entering the fight…`.
  - No locked marker on side 1.
  - Flee: secondary design core `Button` labelled `Flee`, in the move area; first tap turns it into `Flee for real?` with `Stay` next to it; confirm calls `feed.flee()`. Disabled while `revealing`, after `ended`, or while `closed`.
  - `endTitle` from `ended.reason`: `win` Victory, `loss` Defeat, `draw` Draw, `fled` Fled, `timeout` Timed out. Fled and timeout render like a draw stage (both cards stand) without the winner glow.
  - Duel mode is byte-for-byte the same markup and copy as today.
- Preview: `?scene=grimm` builds a Ruby vs Beowolf (`card: 'beowolf'`, rarity 2, level 40) feed: welcome side 0, state with choices, picks resolve after a 600 ms delay into a turn with a clash and damage, two turns, then a win with `notes: ['Your card +**120** XP and **230** Ⱡ.']`. `?scene=grimm-fled` jumps to an end with reason `fled`. The feed implements `flee()` as an immediate `fled` end.

- [ ] **Step 1: Implement.** `npm run check -w www`, `npm run test -w www`: PASS. Prettier.
- [ ] **Step 2: Render.** `npm run dev -w www -- --port 5199 --strictPort --host 0.0.0.0` and screenshot `/activity/duel-preview?scene=grimm` (mid fight, at 390 px and 1280 px wide), `?scene=grimm-fled`, the Flee confirm state, and `/activity/duel-preview` (duel mode unchanged). Check each with vision: no overflow, the Grimm art shows, Flee confirm visible, no watching count.
- [ ] **Step 3: Commit** `feat(activity): the duel screen plays grimm fights`.

### Final

- [ ] `go test -p 1 ./...` with the DB URL, `go vet -p 1 ./...`, `npm run test -w www`, `npm run check -w www`, rulebook unchanged.
- [ ] Whole-branch review, then serve the preview on the Tailscale address for the owner.

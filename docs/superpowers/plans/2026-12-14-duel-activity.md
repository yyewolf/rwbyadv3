# Duel Activity Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Duels become a turn-based Activity screen with a clash triangle, 30-second turns and spectators; Discord keeps only challenge, a "Join duel" button and the result.

**Architecture:** The duel engine (`internal/duel`) gains clash types, a phased `Resolve` and an empty resource slot. `internal/duels` stays the source of truth (row = inputs, replayed) and implements a `live.DuelSource` that the Activity hub (`internal/live`) relays over the existing WebSocket as `mode=duel`: the duel room is a stateless relay that polls the row once a second and pushes turns, state and the end screen. The Svelte client (`www/src/lib/duel`) is built from `@rwby/design-core`.

**Tech Stack:** Go (starlark card scripts, River jobs, ant ORM, gorilla websocket), SvelteKit 5 + Tailwind 4, `@rwby/design-core`.

**Spec:** `docs/superpowers/specs/2026-12-14-duel-activity-design.md`

## Global Constraints

- Branch `feat/duel-activity`. **Local commits only, never push.** Commits GPG-signed (`git commit -S`) and the message ends with the line `Claude-Session: https://claude.ai/code/session_01TrgPsaTNxWNeytvPmHu2en`.
- Never print or commit secrets; dev credentials stay in the gitignored `.env`. Do not edit the `cards` submodule.
- Deleting files: `gio trash <path>` (plain `rm` is blocked).
- Go commands run gently: `GOFLAGS=-p=2 GOMAXPROCS=4 GOTMPDIR=$HOME/.cache/gotmp nice go test ...`.
- npm commands from the repo root with `-w www` (e.g. `npm run check -w www`).
- Every gameplay rule change shows in the rulebook goldens: run `task rules`; when the diff is intended, `task rules-update`, and **read the diff** before committing it. Randomness stays seeded.
- Clash values (spec): `Beats = {dash: [ranged], ranged: [melee], melee: [dash]}`, `BonusPct = 20`, `FirstStrike = true`. Turn timeout **30 s**, first turn **2 min**. Close codes **4013 `no_duel`**, **4014 `duel_over`**.
- Match the surrounding code: comment density, naming, idiom (see existing files in each package).

## Review Focus

1. **The opponent's pending pick leaks** through `state` (choices, locked flags or events before resolution) — a fighter must only ever see that the other side is locked. Test in Task 5 (`TestDuelStateHidesOpponentPick`) and Task 6 (`TestDuelRoomNeverSendsOpponentPick`).
2. **A fighter double-picks or picks from two tabs** — the second pick must be refused with the friendly error, and a second socket of the same player replaces the first (4001), like other modes. Test in Task 6 (`TestDuelRoomReplacesSameFighter`, `TestDuelRoomRefusesSecondPick`).
3. **The turn resolves by timeout while nobody's socket triggered it** — spectators and fighters must still get the turn and the new state within ~1 s (polling). Test in Task 6 (`TestDuelRoomPicksUpExternalTurn`).
4. **A replay of an existing active duel after deploy** — duels created before the change replay with clash now; the fight must not error. Test in Task 2 (`TestReplayIsDeterministicWithClash`).
5. **Spectator connects to a finished duel** — gets the end screen once, then 4014, not an error. Test in Task 6 (`TestDuelRoomFinishedDuelSendsEnd`).

---

### Task 1: Clash types and the matchup table

**Files:**
- Modify: `internal/cards/parser.go` (Attack struct, variant merge if attacks are merged field-wise)
- Create: `internal/duel/clash.go`
- Modify: `internal/duel/rules.go`, `internal/duel/check.go`
- Test: `internal/duel/clash_test.go`

**Interfaces:**
- Produces:
  - `cards.Attack.Clash string` with yaml tag `clash`; `const cards.ClashNone = "none"`.
  - `type duel.ClashRules struct { Beats map[string][]string; BonusPct int; FirstStrike bool }`, field `duel.Rules.Clash ClashRules`, filled by `DefaultRules()` with the global values.
  - `func duel.ClashType(a *cards.Attack) string` — `a.Clash` when set; else `ClashNone` when `a.Power == 0`; else `string(cards.AttackKind(a))`.
  - `func (r ClashRules) Winner(a, b string) int` — 0 when `a` beats `b`, 1 when `b` beats `a`, -1 otherwise (either `none`, equal, or no row).
  - `func (r ClashRules) Types() []string` — sorted keys of `Beats`.
  - `duel.Check` rejects an attack whose `Clash` is neither `""`, `none`, nor a key of `rules.Clash.Beats`, with an error naming card id, attack id and the value.

- [ ] **Step 1: Write the failing tests** in `clash_test.go`:
  - `TestClashWinnerTable`: table over every pair of `{melee, ranged, dash, none}` with `DefaultRules().Clash`: `Winner("dash","ranged")==0`, `Winner("ranged","dash")==1`, `Winner("ranged","melee")==0`, `Winner("melee","dash")==0`, `Winner("melee","melee")==-1`, any pair with `none` → -1.
  - `TestClashTypeDerivation`: `{Power:0, Name:"Take Cover"}` → `none`; `{Power:40, Name:"Sniper Shot"}` → `ranged`; `{Power:40, Name:"Petal Dash"}` → `dash`; `{Power:40, Name:"Scythe Sweep"}` → `melee`; `{Power:40, Name:"Sniper Shot", Clash:"melee"}` → `melee`; `{Power:0, Clash:"dash"}` → `dash`.
  - `TestClashCustomType`: rules with `Beats` extended by `"glyph": {"melee"}` → `Winner("glyph","melee")==0` (types are data).
  - `TestCheckRejectsUnknownClash`: a card map with one attack `Clash:"fire"` → `Check` error containing the card id, the attack id and `fire`; `Clash:"none"` passes.
- [ ] **Step 2:** Run `go test ./internal/duel -run 'Clash' ` — FAIL (undefined).
- [ ] **Step 3:** Implement the interfaces above. Check card YAML variant merging in `parser.go` keeps `Clash` like the other attack fields.
- [ ] **Step 4:** Run `go test ./internal/duel ./internal/cards` — PASS. `task rules` will differ in the cards library and duel defaults; add to the `duel` rulebook (`internal/duel/rules_test.go`) a section "Clash" listing the `Beats` table, `BonusPct`, `FirstStrike`, and a section listing `card attack -> clash type` for every attack in the library (sorted). `task rules-update`, read the diff, confirm only additions.
- [ ] **Step 5: Commit** `feat(duel): clash types and matchup table`.

### Task 2: Phased resolution, clash outcome, bonus, on_clash, resources

**Files:**
- Modify: `internal/duel/fight.go`, `internal/duel/event.go`, `internal/duel/damage.go`, `internal/duel/script.go`, `internal/duel/script_ctx.go`, `internal/duel/library.go`
- Test: `internal/duel/clash_fight_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces:
  - `duel.EventClash EventKind = "clash"`: `Actor` = winner, `Target` = loser, `Attack` = winner's choice id, `Text` = loser's choice id. Emitted after turn start, before any action, only when `Winner(...) >= 0`.
  - `Resolve` split into methods `turnStart()`, `clashOf(a, b Choice) int` (-1 or winning side; semblance → `none`), `orderOf(a, b Choice, winner int) [2]Side`, `act(order [2]Side, choices [2]Choice, winner int)`, `turnEnd()`. Behaviour without a clash is byte-identical to today (the goldens for fights without clashes must not move).
  - Bonus: while the winner's action runs, `applyDamage` multiplies `amount` by `(100+BonusPct)/100` (integer, before `before_hit` hooks) for damage whose `src` is the winner and `Source` is `attack`, `semblance` or `script`. Implement with a `boost int` field on Fight (-1 when none), set around the winner's `performAction` only.
  - First strike: with `FirstStrike` the winner acts first; otherwise existing priority order.
  - A stunned winner still loses its action; the clash event is still emitted. Dodge still applies.
  - Hook `on_clash(ctx, won)` (`won` is a starlark bool), added to `fixedHooks`, called for side 0 then side 1 right after the clash event.
  - `fighterState.resources map[string]int`; `FighterView.Resources map[string]int` (nil when empty); script ctx builtins `ctx.resource(name) -> int` and `ctx.add_resource(name, n)` (result floored at 0). No engine code sets any resource.
  - `func (f *Fight) History(s Side) []Choice` — the choices side `s` played, in order (for policies).

- [ ] **Step 1: Write the failing tests** in `clash_fight_test.go`, using two hand-built cards (stats fixed, dodge disabled via `Rules.DodgeBase=0, DodgeCap=0`):
  - `TestClashWinnerActsFirst`: A slow dash (speed 0) vs B fast ranged (speed 50): events after `turn` start with `clash` (Actor 0), and A's `action` precedes B's.
  - `TestClashBonusAppliedOnce`: same matchup, A power 100 vs dummy armor 0: A's damage event amount equals `base*120/100` where `base` is the amount of the same attack in a no-clash turn (B picks a `none` attack); B's damage is unboosted.
  - `TestNoClashSameType`: melee vs melee → no `clash` event, order by priority.
  - `TestNoClashSemblance`: semblance vs anything → no `clash` event.
  - `TestStunnedClashWinnerLosesAction`: A stunned beforehand, A wins the clash → `clash` event then `stunned` for A, no A damage.
  - `TestOnClashHook`: a script card defining `on_clash(ctx, won)` that logs `"won"`/`"lost"` via `ctx.log` → log event with the right text for each side.
  - `TestResourcesFromScript`: an attack script doing `ctx.add_resource("combo", 2)` → `Snapshot(s).Resources["combo"] == 2`; `ctx.add_resource("combo", -5)` → 0.
  - `TestReplayIsDeterministicWithClash`: two fights from the same seed and choice list (10 turns, mixed types) produce identical event slices.
- [ ] **Step 2:** `go test ./internal/duel -run 'Clash|Resources|Replay'` — FAIL.
- [ ] **Step 3:** Implement. Keep each phase method short; comments in the style of `fight.go`.
- [ ] **Step 4:** `go test ./internal/duel/...` — PASS, then `task rules`. Expected: `internal/duel` goldens change where clashes happen (every-card-vs-dummy, replays), and downstream (`internal/pve`, `internal/arenas` if they use `duel.Fight`). Read the diff: changes must be explained by clash events/order/bonus only. `task rules-update`. In the commit body, summarise the win/turn changes in the every-card-vs-dummy table (count of rows changed, winners flipped).
- [ ] **Step 5: Commit** `feat(duel): clash resolution, on_clash hook and resource slot`.

### Task 3: Balance check in duelsim

**Files:**
- Modify: `cmd/duelsim/policy.go`, `cmd/duelsim/main.go`, `cmd/duelsim/report.go` as needed
- Test: `cmd/duelsim/main_test.go`
- Create: `docs/superpowers/notes/2026-12-14-clash-balance.md`

**Interfaces:**
- Consumes: `Fight.History`, `ClashType`, `ClashRules`.
- Produces: policy `clash` — predicts the opponent's next clash type as the most frequent type in their last two choices (ties: the latest), picks the legal attack that beats it with the highest power; with no prediction or no such attack, falls back to greedy. Flags on `matrix`/`bench`: `--clash-bonus N` (sets `BonusPct`) and `--no-clash` (empties `Beats`).

- [ ] **Step 1:** Test `TestClashPolicyCountersLastType`: opponent history `[ranged, ranged]`, own legal attacks dash(power 30) and melee(power 60) → policy picks the dash. Test `TestMatrixFlags`: `--no-clash` run on two cards yields no `clash` events (via the fight command output or the bench path).
- [ ] **Step 2:** run, FAIL. **Step 3:** implement. **Step 4:** PASS.
- [ ] **Step 5: Measure.** Run `matrix --policy clash -n 100` over character cards (skip Grimm) with `--no-clash` and with the default (20). If one run takes over 10 minutes, use `-n 30`. Compute per matchup |Δ win %|. Acceptance (spec): max ≤ 15 points, median < 8. If it fails, re-run with `--clash-bonus 15`, then 10; set `DefaultRules().Clash.BonusPct` to the highest passing value and `task rules-update` (read the diff). Write the note file: command lines, max/median Δ, the 10 largest movers, chosen bonus.
- [ ] **Step 6: Commit** `feat(duelsim): clash-aware policy and balance check`.

### Task 4: Duel timing and turn log

**Files:**
- Modify: `internal/duels/engine.go`
- Create: `internal/duels/replay.go`
- Test: `internal/duels/replay_test.go`, `internal/duels/rules_test.go`

**Interfaces:**
- Produces:
  - `TurnTimeout = 30 * time.Second`, new `FirstTurnTimeout = 2 * time.Minute` used by `Accept` for turn 1's deadline; later turns use `TurnTimeout`.
  - `type TurnLog struct { Turns [][]duel.Event; Fight *duel.Fight }` and `func Replay(lib *duel.Library, d *models.Duel) (*TurnLog, error)` — rebuilds the fight from the row's fighters, seed and choices, keeping each turn's events (same construction as `BuildFight`; share code, don't duplicate).
  - `type Recap struct { ClashesWon [2]int; Damage [2]int; BiggestHit struct{ Side int; Attack string; Amount int }; Turns int }` and `func RecapOf(log *TurnLog) Recap`.
- [ ] **Step 1:** Tests: `TestReplayMatchesBuildFight` (same final `Snapshot` both sides as `BuildFight` for a 6-turn choice list); `TestRecapCounts` on a hand-made event list (2 clashes for side 0, damages summed per actor, biggest hit picked); `TestFirstTurnDeadline` on the pure state helper if one exists, else on the constant values in the `duels` rulebook (add `FirstTurnTimeout` there).
- [ ] **Step 2–4:** FAIL → implement → PASS; `task rules`, `task rules-update` (timeouts changed), read diff.
- [ ] **Step 5: Commit** `feat(duels): 30 s turns, replay log and recap`.

### Task 5: Duel view and DuelSource

**Files:**
- Create: `internal/duels/view.go`, `internal/live/duel_source.go`
- Modify: `internal/duels/engine.go` (only if a helper is needed)
- Test: `internal/duels/view_test.go`

**Interfaces:**
- Consumes: Task 4 (`Replay`, `RecapOf`), `Engine.OpenDuel`, `Engine.Pick`, `friendly` error mapping in `internal/commands/duels` (move the mapping into `internal/duels` as `FriendlyError(err error) string` and use it from both places).
- Produces, in `internal/live/duel_source.go` (`internal/live` already depends on `internal/duels`, so **`internal/duels` must never import `live`**; the adapter lives in `live`):
  ```go
  var ErrNoDuel = errors.New("live: no such duel")
  type DuelSource interface {
      // Find resolves which duel to show: duelID when not empty, else the player's open active duel. ErrNoDuel when none.
      Find(ctx context.Context, playerID, duelID string) (uuid.UUID, error)
      // Version is a cheap fingerprint of the row (turns played, pending flags, status) to detect changes when polling.
      Version(ctx context.Context, id uuid.UUID) (string, error)
      // Side is 0 or 1 for a fighter, -1 for a spectator.
      Side(ctx context.Context, id uuid.UUID, playerID string) (int, error)
      // Messages: state is the JSON `state` message for that viewer; turn is the last resolved turn's `turn` message (nil before turn 1); end is the `end` message once finished, else nil.
      Messages(ctx context.Context, id uuid.UUID, viewer string, watching int) (state, turn, end []byte, err error)
      // Pick plays a fighter's move; the error's Error() is user-facing text.
      Pick(ctx context.Context, id uuid.UUID, playerID, choice string) error
      // ChannelDuels lists active duels whose message is in the channel.
      ChannelDuels(ctx context.Context, channelID string) ([]ChannelDuel, error)
  }
  type ChannelDuel struct { ID string `json:"id"`; Names [2]string `json:"names"`; Turn int `json:"turn"` }
  func NewDuelSource(e *duels.Engine) DuelSource // thin adapter over the duels functions below
  ```
- Produces, in `internal/duels/view.go`: pure builders `StateMessage(d *models.Duel, f *duel.Fight, viewer string, watching int) []byte`, `TurnMessage(n int, events []duel.Event) []byte`, `EndMessage(d *models.Duel, notes []string, r Recap) []byte`, plus Engine methods the adapter needs: `(e *Engine) Load(ctx, id uuid.UUID) (*models.Duel, error)`, `(e *Engine) ActiveInChannel(ctx, channelID string) ([]*models.Duel, error)`, `(e *Engine) Library() *duel.Library`. Message shapes, JSON keys exactly as the spec's §3:
  - `state`: `{t:"duel", turn, deadline (unix ms), status, side, fighters:[2]{name, card, rarity, level, hp, mhp, aura, maxa, statuses:[{name,strength,turns,stat}], resources}, locked:[2]bool, choices (only for the viewer's own side; [] for spectators and the opponent): [{id, name, clash, power, cd (turns left, 0 when ready), cost, legal, reason}], watching}`. `reason` is "cooldown", "aura" or "" .
  - `turn`: `{t:"turn", n, events:[{k, a, tg, atk, st, src, txt, amt, ad, hd}]}` — one-letter-ish keys mapping `duel.Event` (Kind, Actor, Target, Attack, Status, Source, Text, Amount, AuraDamage, HealthDamage).
  - `end`: `{t:"end", winner (side or -1), reason, notes [], recap{clashes:[2], damage:[2], biggest{side, attack, amount}, turns}}`.
  - The end `notes` are the rewards lines; store them nowhere new — rebuild them with the existing reward-line renderer from the row (see `internal/duels/rewards.go`), or send `[]` if that would need new persistence (builder's call, say which in the report).
- [ ] **Step 1:** Tests in `view_test.go` with a hand-built `models.Duel` and a fight from `BuildFight`:
  - `TestDuelStateHidesOpponentPick`: row with `PendingB` set, viewer = challenger → `locked == [false, true]`, `choices` only side 0's, and the JSON bytes do not contain the pending choice id string.
  - `TestDuelStateSpectator`: viewer not on the row → `side == -1`, `choices == []`.
  - `TestDuelStateChoiceReasons`: an attack on cooldown → `legal:false, reason:"cooldown"`; a semblance the fighter can't afford → `reason:"aura"`.
  - `TestTurnMessageKeys`: events of one resolved turn → JSON has `"t":"turn"` and the event keys above.
- [ ] **Step 2–4:** FAIL → implement → PASS (`go test ./internal/duels ./internal/live`).
- [ ] **Step 5: Commit** `feat(duels): activity view and duel source`.

### Task 6: Hub duel room

**Files:**
- Create: `internal/live/duel_room.go`
- Modify: `internal/live/hub.go` (mode switch, close codes, Hub holds `duels DuelSource`, `Stop` stops duel rooms, `client.read`/`write` generalised over a small interface so both room kinds use them), `internal/live/hub.go` state endpoint, `internal/app/app.go` (build the duel engine in the game module too — reuse the bot module's engine when both run; pass `live.NewDuelSource(engine)` via `HubOptions.Duels`)
- Test: `internal/live/duel_room_test.go`

**Interfaces:**
- Consumes: Task 5 `DuelSource`.
- Produces:
  - `HubOptions.Duels DuelSource` (nil → `mode=duel` closes 4013).
  - `closeNoDuel = 4013`, `closeDuelOver = 4014`.
  - `serveWS`: `mode=duel[&duel=<id>]` → `Find` (ErrNoDuel → 4013 `no_duel`), one `duelRoom` per duel id in `Hub.duelRooms`.
  - `duelRoom`: no tick. Loop over: client joins/leaves, client messages `{t:"pick", c}` (fighters only; spectators ignored; on error push `{t:"err", m}`), a 1 s poll ticker calling `Version` — on change, broadcast the `turn` message (if its `n` is new), then each client's own `state`; on `end`, broadcast it once, hold `EndScreen`, then close everyone with 4014 `duel_over`. After a successful pick, poll immediately. Idle stop with nobody connected after `IdleStop`. Same-player reconnect replaces the old socket with 4001. `welcome` `{t:"welcome", v:1, mode:"duel", id: playerID, side}` is the first message, then `state` (and `end` if already finished).
  - State endpoint: `duel` (`{id}` of the player's open active duel, or null) and `channelDuels` (`[]ChannelDuel`, needs `channel` query param; empty when no param) added to `stateResponse`.
- [ ] **Step 1: Write the failing tests** with a fake `DuelSource` (in-memory, `Version` from a counter) and the existing `memStore`/`hubTest` helpers:
  - `TestDuelRoomNoDuel` → close 4013.
  - `TestDuelRoomWelcomeThenState` (fighter side 0) and spectator side -1.
  - `TestDuelRoomRelaysPick`: fighter sends pick → fake records `(id, player, choice)`.
  - `TestDuelRoomRefusesSecondPick`: fake returns error "you already locked in" → client gets `{t:"err", m:...}`.
  - `TestDuelRoomSpectatorPickIgnored`.
  - `TestDuelRoomPicksUpExternalTurn`: bump the fake's version and turn message → every client gets `turn` then `state` within 1.5 s.
  - `TestDuelRoomNeverSendsOpponentPick`: the fake's per-viewer state differs; each client gets its own bytes.
  - `TestDuelRoomFinishedDuelSendsEnd`: fake finished → `welcome`, `state`, `end`, then close 4014 after `EndScreen` (set short in the test).
  - `TestDuelRoomReplacesSameFighter`: second socket same player → first closed 4001.
  - `TestStateIncludesDuel`: state endpoint returns `duel.id` and `channelDuels` from the fake.
- [ ] **Step 2–4:** FAIL → implement → PASS (`go test -race ./internal/live`). Existing hub tests must stay green.
- [ ] **Step 5: Commit** `feat(live): duel room over the activity socket`.

### Task 7: Discord side — Join duel

**Files:**
- Modify: `internal/duels/render.go`, `internal/commands/duels/components.go`, `internal/commands/duels/command.go` (routes), `internal/commands/duels/subcommands.go` (`/duel status`)
- Test: `internal/duels/render_test.go`

**Interfaces:**
- Produces: `JoinRow(d *models.Duel) discord.LayoutComponent` — one primary button "Join duel", custom id `/duel/<id>/join`; component handler `Join` calls `event.LaunchActivity()` for any user (as `internal/commands/dungeons/create.go` does). Active duel message: `FightEmbed` without the event log — title, turn number, one compact line per fighter (`Bar` HP + numbers), deadline as a Discord relative timestamp `<t:unix:R>`. Finished: `OutcomeEmbed` gains one recap line ("Clashes won 3–1 · Biggest hit Petal Dash 84"), no components. Remove `ChooseRow`, `ChoiceRow`, `choiceLabel` if unused, and the `Choose`/`Pick` handlers and routes.
- [ ] **Step 1:** Tests: `TestActiveDuelMessageHasJoinButton` (custom id `/duel/<id>/join`, label `Join duel`); `TestActiveDuelEmbedHasNoLog` (no event lines in fields); `TestOutcomeHasRecapLine`.
- [ ] **Step 2–4:** FAIL → implement → PASS; `go build ./...`, `go vet ./...`.
- [ ] **Step 5: Commit** `feat(duels): join duel button replaces the move picker`.

### Task 8: Activity duel screen

**Files:**
- Create: `www/src/lib/duel/types.ts`, `www/src/lib/duel/Duel.svelte`, `www/src/lib/duel/reveal.ts`, `www/src/routes/activity/duel-preview/+page.svelte`
- Modify: `www/src/lib/arena/net.ts` (close codes 4013 → `{kind:'noDuel'}`, 4014 → `{kind:'duelOver'}`; a `send(msg)` if missing), `www/src/routes/activity/+page.svelte` (view `duel`, spectate list), `www/package.json` only if a dependency is truly needed (avoid)

**Interfaces:**
- Consumes: Task 6 messages and close codes; `ArenaNet<M>` with `params: { mode: 'duel', duel?: id }`; `/apis/arena/state` with `channel=<session.channelId>` → `duel`, `channelDuels`.
- Produces: `Duel.svelte` props `{ session, duelId?: string, onLeave: () => void, source?: DuelFeed }` where `DuelFeed` (in `types.ts`) is `{ subscribe(on: (m: DuelMessage) => void): () => void; pick(c: string): void }`; without `source` it builds one over `ArenaNet`. `reveal.ts` exports `function beats(events: TurnEvent[]): Beat[]` turning a turn's events into an ordered list of beats `{ kind, side, text, amount?, durationMs }` (clash 900 ms, action/damage/dodge/stun/heal/status 500 ms, aura regen and turn markers 0 = merged), pure and unit-testable.
- Screen (spec §5, mockup there): `.ra-backdrop`; two `GameCard` (`icon` = card art URL the arena uses, `rarity`, `level`), `ProgressBar` for HP and Aura, status chips, a log `Panel` showing the current beat text; move `Button`s with clash icon (⚔ melee, ➶ ranged, » dash, none), power, cooldown, aura cost; disabled + reason when illegal; countdown from `deadline`; "Locked in — waiting" after a pick and a face-down marker on the opponent while `locked`; clash legend; `👁 N watching`. On `turn`: flip both picks, clash banner, then play `beats` one by one with bars animating; new `state` applies after the beats finish. `prefers-reduced-motion`: no lunges or flips, numbers and bars only. Spectators: no move buttons. End: winner card spring flare (`--ra-ease-spring`), notes, recap; then `onLeave` on 4014 after the user taps "Back". Under 480 px wide the cards stack vertically.
- Landing (`+page.svelte`): after `/apis/arena/state` (now passed `channel`), if `duel` → view `duel` as fighter; else if `channelDuels.length` → a list "Duels in this channel" with a Watch button each (→ view `duel` with `duelId`); else the current lobby. Order per spec: own duel, channel duels, dungeon run, arena/lobby.
- `duel-preview` route: dev-only (`import.meta.env.DEV`, otherwise renders nothing), drives `Duel.svelte` with a canned `DuelFeed` (welcome, state, a turn with a clash, a dodge and a stun, the next state, then end) on a timer, with a toggle for spectator view.
- [ ] **Step 1:** `www` has no test runner: add `vitest` `^5.1.2` (the version `design/core` uses) to `www` devDependencies with a `"test": "vitest run"` script. Unit test `www/src/lib/duel/reveal.test.ts`: clash beat first, aura regen and turn markers merged away, durations as above, a knockout ends the list.
- [ ] **Step 2–4:** FAIL → implement → PASS. `npm run check -w www` 0 errors; `npm run build -w www` passes.
- [ ] **Step 5: Screenshots.** `npm run dev -w www`, open `/activity/duel-preview` headless with Playwright Chromium (`~/.cache/ms-playwright`) at 1280×720 and 390×844, fighter and spectator, mid-reveal and end screen. Save PNGs to the session scratchpad and list their absolute paths in the report. Look at them: fix anything broken (overlaps, unreadable text, unstyled kit components).
- [ ] **Step 6: Commit** `feat(www): duel activity screen`.

### Task 9: Wrap-up

- [ ] `GOFLAGS=-p=2 GOMAXPROCS=4 nice go test ./...`, `go vet ./...`, `gofmt -l .` (empty), `task rules` clean, `npm run check -w www`, `npm run build -w www`.
- [ ] Update `docs/ROADMAP.md` if it lists duels, and the spec's Status line to "implemented on feat/duel-activity".
- [ ] Commit `docs: duel activity status`. Do not push.

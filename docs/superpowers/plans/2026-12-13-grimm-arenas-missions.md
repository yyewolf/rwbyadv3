# Grimm, arenas and mission flavours Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Grimm cards to fight alone (`/grimm`) and as a server (arenas), and then to own and send
on hunts; plus v2 flavours for missions and hunts.

**Architecture:** Grimm are `type: grimm` cards in the cards repo, run by the existing duel engine.
A shared greedy AI plays the Grimm side. Solo and arena fights are rows of a new `pve_fights`
table, replayed from seed + choices like duels. An arena is one `arenas` row whose shared pool
adds up the boss damage from every participant's personal 1v1 fight.

**Tech Stack:** Go, disgo, ant ORM, goose migrations (`go run ./cmd/migrate diff <name>`), River
jobs, Starlark cards, Python importer scripts.

**Spec:** `docs/superpowers/specs/2026-12-13-grimm-arenas-missions-design.md`

## Global Constraints

- Work in Go 1.x as the repo does; `GOTMPDIR=$HOME/.cache/gotmp`. Never run `go clean -cache`,
  never clear any cache, never `rm -rf`.
- Migrations only via `go run ./cmd/migrate diff <snake_name>` after editing `internal/models`.
  Hand-edit the generated SQL only where a step says so.
- Card XP and rewards go through the existing helpers (`card.GetXPReward`, `card.GiveXP`, the
  level-up notifications used by `internal/duels/rewards.go`).
- Every user-facing reply is ephemeral unless the step says public.
- Commit messages: conventional commits (`feat(grimm): ...`), one commit per task at least.
- Tests: `go test ./...`; DB tests need `TEST_DATABASE_URL` and a **fresh** database.
- Duels behaviour must not change: `go test ./internal/duels/... ./internal/commands/duels/...`
  stays green after every task.

## Review Focus

1. **Two clicks on the same turn** (double click, or a click racing the timeout job) must resolve
   the turn once. Lock the `pve_fights` row `FOR UPDATE` and check the turn number (Task 4 test
   `TestPickTwiceSameTurn`).
2. **An arena pool hit by many fights at once** must add every hit exactly once and finish the
   arena once (Task 5 DB test `TestArenaConcurrentHits`).
3. **A selected card that's on a mission, listed or deleted** when `/grimm fight` or arena Join is
   used: refuse with a message, never snapshot an unavailable card (Task 4 and 5 tests).
4. **The bot restarting mid-fight or mid-arena:** fights rebuild from the row, and arena deadline
   jobs survive because they're River jobs (Task 4 replay test, Task 5 deadline test).
5. **No Grimm in normal boxes, and no character in Grimm boxes** (Task 1 and Task 7 tests).

---

### Task 1: Grimm cards

**Files:**
- Create: `scripts/port_grimm.py`, `scripts/test_port_grimm.py`
- Modify: `internal/filters/cond.go` (add `IsType`), `internal/lootbox/utils.go`
- Test: `internal/filters/cond_test.go`, `internal/lootbox/lootbox_test.go`
- Output (cards submodule, committed by the coordinator): `cards/yml/<grimm-id>.yaml`,
  `cards/img/<grimm-id>/battle.png`

**Interfaces:**
- Produces: 11 cards with `type: grimm`, ids = kebab-case of the v2 file names:
  `beowolf, boarbatusk, cenitaur, nevermore, nuckelavee, petra-geist, queen-lancer,
  regular-deathstalker, sabyr, teryx, wyvern` plus any other `CharacterStruct`-like file in
  `RWBY-Adventuresv2/grimms/` except `Loader.go` and `Spe.go`.
- Produces: `filters.IsType(t cards.CardType) SingleFilter`.

- [ ] **Step 1:** Write `scripts/test_port_grimm.py` (unittest) on a sample `GrimmStruct` string
  (copy `grimms/Beowolf.go`). Assert:
  - id `beowolf`, `type: grimm`, `team: Grimm`, `categories: [Grimm, Classic]` (from v2
    `Category`), `base_stats.health 180, armor 20, damage 48, healing 0`, `aura = round(0.5 ×
    health) = 90`, `speed` like the character importer;
  - attack `lunge` has `power = round(1.6 × 38) = 61`, `speed 26`, `stun 23`, `cooldown 2`
    (`Every − 1` when `Every ≥ 3`);
  - the semblance comes from `Special`: `power = round(1.6 × 53) = 85`, `aura_cost = clamp(15 ×
    4, 20, 60) = 60`, `desc` from `Desc`.
- [ ] **Step 2:** `python3 -m pytest -q scripts/test_port_grimm.py` fails (no module).
- [ ] **Step 3:** Implement `scripts/port_grimm.py` by **importing** `scripts/port_attacks.py`
  helpers (`power_of`, `heal_of`, `aura_cost_of`, `semblance_parts`, `semblance_yaml`,
  `round_half_up`, `yaml_scalar`). Parse the Grimm struct fields (`GrimmStatsStruct`,
  `GrimmAttacksStruct`, `Special: GrimmSpe{ Every, Main, Desc }`, `SpePriority`). CLI:
  `python3 scripts/port_grimm.py --cards cards [--v2 ~/workspace/RWBY-Adventuresv2]`. It writes
  one YAML per Grimm and copies
  `RWBY-Adventuresv2/main/static/database/grimms/<Name>/Default.png` to
  `cards/img/<id>/battle.png` when that file exists.
- [ ] **Step 4:** Tests pass. Run the script, then
  `go run ./cmd/duelsim --cards cards/yml check` prints `check ok: <N> cards` with N = 184 + the
  Grimm count.
- [ ] **Step 5:** Test first in `internal/filters/cond_test.go`:
  `IsType(cards.CardTypeGrimm)` is true for a grimm card and false for a character. In
  `internal/lootbox/lootbox_test.go`: `NormalLootBox`, `RareLootBox`, `SpecialLootBox` and
  `LimitedLootBox` never pick a grimm card from a map with one character and one grimm (call
  `PickCard` 200 times on fresh boxes built the same way; export a test helper if the package vars
  cache `possibilities`). Then add `IsType`, and replace `filters.All()` in the four boxes with
  `filters.IsType(cards.CardTypeCharacter)`. Note: an empty `type` must count as character (check
  the parser default; if `Type` can be empty, `IsType(character)` matches `""` too).
- [ ] **Step 6:** `go test ./internal/filters/... ./internal/lootbox/... ./internal/cards/...`
  passes. Commit (`feat(grimm): port v2 Grimm as grimm cards, keep them out of normal boxes`).

### Task 2: Shared AI and exported fight helpers

**Files:**
- Create: `internal/duel/ai/greedy.go`, `internal/duel/ai/greedy_test.go`
- Modify: `cmd/duelsim/policy.go` (use `ai.Greedy`), `internal/duels/fights.go`,
  `internal/duels/render.go`

**Interfaces:**
- Produces: `ai.Greedy(f *duel.Fight, s duel.Side, card *cards.Card) duel.Choice` (the body of
  today's `greedyPolicy`/`greedyScore`, moved).
- Produces in `internal/duels` (exported, used by `internal/pve`):
  - `BuildFight(lib *duel.Library, fighters []models.DuelFighter, seed int64, choices []models.DuelChoices) (*duel.Fight, error)`:
    today's `rebuild` without the `*models.Duel`. `FightCache.rebuild` calls it.
  - `ParseChoice(s string) duel.Choice`, `ChoiceString(c duel.Choice) string`,
    `Legal(f *duel.Fight, s duel.Side, c duel.Choice) bool`: renamed exports of the existing
    helpers.
  - `FighterFields(snaps []models.DuelFighter, names [2]string, fight *duel.Fight) []discord.EmbedField`:
    the field loop from `FightEmbed`. `FightEmbed` calls it.
  - Keep `Render`, `Bar`, `ErrCardMissing` as they are.

- [ ] **Step 1:** `greedy_test.go`: for a fight built from `internal/duel/testdata` cards (or two
  inline `cards.Card`s), `ai.Greedy` returns a choice contained in `f.Choices(s)`. It returns the
  higher-power attack when both are legal, and a zero `duel.Choice{}` when there are no choices.
  It is deterministic: the same fight state gives the same choice twice.
- [ ] **Step 2:** Run it: it fails.
- [ ] **Step 3:** Move the code, make duelsim's greedy policy call `ai.Greedy` with `cardOf[s]`,
  and do the `internal/duels` exports listed above (rename call sites).
- [ ] **Step 4:** `go test ./internal/duel/... ./internal/duels/... ./cmd/duelsim/...` passes, and
  `go run ./cmd/duelsim --cards cards/yml bench ruby nora -n 200` prints the same numbers before
  and after (record both in the commit body).
- [ ] **Step 5:** Commit (`refactor(duel): shared greedy AI, exported fight helpers`).

### Task 3: Mission flavours

**Files:**
- Modify: `internal/models/models.go` (`Expedition.Flavor string`), migration via `diff
  expedition_flavor`
- Create: `internal/commands/missions/flavors.go`, `internal/commands/missions/flavors_test.go`
- Modify: `internal/commands/missions/missions.go` (start + status), `worker.go` / `rewards.go`
  (return DM)

**Interfaces:**
- Produces: `type Flavor struct{ ID, Title, WinText string }`;
  `Flavors(kind models.ExpeditionKind) []Flavor`;
  `FlavorByID(kind models.ExpeditionKind, id string) (Flavor, bool)`;
  `PickFlavor(kind models.ExpeditionKind, rng *rand.Rand) Flavor`.

- [ ] **Step 1:** Tests:
  - mission ids are exactly `search_rescue, search_destroy, perimeter_defense, village_security,
    bounty, escort`, and hunt ids are exactly `find_baby, destroy_town, kill_hero, salem_task,
    restore_sleep, destroy_beacon`;
  - titles are the v2 strings (`"Search and Rescue"`, ..., `"Find a Baby Grimm"`, ...,
    `"Destroy Beacon"`);
  - every flavour has a non-empty `WinText`;
  - `FlavorByID(kind, "")` returns `false`;
  - `PickFlavor` always returns a member of `Flavors(kind)`.
- [ ] **Step 2:** It fails. **Step 3:** Implement. Take the WinTexts from the v2 functions in
  `RWBY-Adventuresv2/main/commands/missions/utilities.go` (`missionWinMessages`, the hunt
  equivalent). Keep the `{mission.Earned}` placeholder, renamed `{earned}`, and fill it with
  v3's reward summary.
- [ ] **Step 4:** Add `Flavor` to the model and generate the migration (column `flavor text NOT
  NULL DEFAULT ''`; hand-add the default if diff omits it). Start picks a flavour, and the start
  reply reads `Your card left on a **<Title>** <kind>, it will be back <t:..:R>.`. `/mission
  status` shows the title, and the return DM uses `WinText` when the flavour is known, otherwise
  today's text.
- [ ] **Step 5:** `go build ./... && go test ./internal/commands/missions/...` pass. Commit.

### Task 4: Solo PvE (`/grimm fight`, `/grimm flee`)

Depends on Tasks 1 and 2.

**Files:**
- Modify: `internal/models/models.go` (`PveFight`, enums in `enums.go`, `PlayerLimit.GrimmRewardedToday int`), migration `diff pve_fights`
- Modify: `internal/app/cleanup.go` (reset `GrimmRewardedToday` daily, next to `DuelsRewardedToday`)
- Create: `internal/pve/engine.go`, `state.go`, `rewards.go`, `worker.go`, `render.go` + `_test.go` for each
- Create: `internal/commands/grimm/command.go`, `components.go`; register in `internal/commands/commands.go`

**Interfaces:**
- Consumes: Task 2's `duels.BuildFight`, `ParseChoice`, `ChoiceString`, `Legal`, `FighterFields`,
  `Render`, and `ai.Greedy`. Grimm card ids come from `cards.Cards` filtered by `Type ==
  cards.CardTypeGrimm`.
- Produces:
  ```go
  type PveFight struct {
      ID uuid.UUID; CreatedAt, UpdatedAt time.Time
      PlayerID string; CardID uuid.UUID
      Kind PveKind            // "solo" | "arena"
      ArenaID *uuid.UUID
      Fighters ant.JSON[[]DuelFighter] // [player card, grimm]
      Seed int64
      Choices ant.JSON[[]DuelChoices]   // [player, grimm]
      Missed int
      Status PveStatus        // "active" | "finished"
      Result *PveResult       // "win" | "loss" | "draw" | "fled" | "timeout"
      BossDamage int
      ChannelID, MessageID string
      TurnDeadline time.Time
      Player *Player
  }
  ```
  ```go
  package pve
  const TurnTimeout = 2 * time.Minute
  const MaxRewardsPerDay = 10
  type Engine struct{ ... }
  func NewEngine(d *deps.Deps) (*Engine, error)
  func Current() *Engine
  func (e *Engine) SetRenderer(r Renderer)
  func (e *Engine) Start(ctx context.Context, playerID string, kind models.PveKind, arena *models.Arena, grimmType string, grimmLevel int64) (*models.PveFight, error)
  func (e *Engine) Pick(ctx context.Context, fightID uuid.UUID, userID, choice string, turn int) (PickOutcome, error)
  func (e *Engine) Flee(ctx context.Context, playerID string) error
  func (e *Engine) TurnTimeout(ctx context.Context, fightID uuid.UUID, turn int) error
  func (e *Engine) EndForArena(ctx context.Context, tx *models.DB, arenaID uuid.UUID, result models.PveResult) ([]*models.PveFight, error)
  // OnBossDamage is set by the arenas package (Task 5); nil for solo.
  var OnBossDamage func(ctx context.Context, tx *models.DB, f *models.PveFight, dmg int) (arenaWon bool, err error)
  type PickOutcome struct{ Fight *models.PveFight; Events []duel.Event; Finished bool; Notes []string }
  var ErrNotOpen, ErrWrongPlayer, ErrNoSelectedCard, ErrCardUnavailable error
  ```
  (`models.Arena` is declared in Task 5. In this task `Start` takes `arena *models.Arena`. Add a
  minimal `Arena` model with only `ID` here if Task 5 hasn't landed, and Task 5 extends it.)

- [ ] **Step 1: tests (pure, no DB)** in `internal/pve/state_test.go` and `rewards_test.go`:
  - `TestGrimmLevel`: `grimmLevel(cardLevel=1, rng)` lies in `[1,3]`, `grimmLevel(10)` in
    `[8,12]`; never below 1.
  - `TestLiensReward`: `liens(grimmLevel=10) == 80` (`30 + 5 × level`).
  - `TestRewardCap`: the 11th win in a day gives no rewards (`capped(limit=10) == true`).
  - `TestReplay`: build a fight against `beowolf` from testdata, play 5 turns with the player
    taking the first legal choice and the Grimm `ai.Greedy`, store the choices, rebuild with
    `duels.BuildFight`, and compare `fight.Snapshot` for both sides.
  - `TestMissedTwiceFlees`: the state transition after 2 consecutive timeouts gives `Result ==
    fled`, `Finished == true`.
- [ ] **Step 2:** Tests fail. **Step 3:** Implement the model, enums, migration and the `pve`
  package:
  - `Start` runs in a tx: lock the player row; refuse a second active `pve_fights` row
    (`ErrNotOpen`); the selected card must exist and be `Available` (`ErrNoSelectedCard` /
    `ErrCardUnavailable`); snapshot it with the same fields as `duels.snapshot`; the Grimm
    snapshot uses `grimmType`, `grimmLevel`, `IV 50`, rarity rolled with
    `stats.Roll(stats.NormalLootExp)` mapped like `lootbox.roll`. Schedule the turn timeout job.
  - `Pick`: lock the row, check `turn == len(Choices)+1`, check `Legal`, compute the Grimm move
    with `ai.Greedy`, `Resolve`, append the pair, and add the boss's health lost this turn to
    `BossDamage`. When `Kind == arena` and `OnBossDamage != nil`, call it in the same tx. On
    finish, set the Result (win if the Grimm's health hit 0, loss if the player's did, draw on
    the turn cap) and grant rewards for solo wins (card XP like a duel win, Liens, increment
    `GrimmRewardedToday`, respecting the cap). Arena fights get no per-fight rewards (Task 5 pays
    out). Reset `Missed` on a pick.
  - `TurnTimeout(id, turn)`: no-op if the turn moved on; otherwise play the player's first legal
    choice, `Missed++`, and at 2 finish as `fled`.
  - Fight cache: a small map like `duels.FightCache`, keyed by fight id, rebuilt via
    `BuildFight`; forget on error or finish.
- [ ] **Step 4: DB tests** (`engine_db_test.go`, skip without `TEST_DATABASE_URL`):
  `TestStartRefusesUnavailableCard` (card with `Available=false` → `ErrCardUnavailable`),
  `TestStartOnlyOneActive`, and `TestPickTwiceSameTurn` (two `Pick` calls with the same turn →
  the second returns an error and `len(Choices)==1`).
- [ ] **Step 5: Discord command** `internal/commands/grimm`:
  - `/grimm fight` picks a random grimm card id uniformly and posts the **public** fight embed:
    title `⚔️ <card> vs <Grimm>`, built with `duels.FighterFields` and `duels.Render`. It has one
    `Choose move` button, custom id `/grimm/choose/<fightID>`. The ephemeral move picker reuses
    the duels pattern in `internal/commands/duels/components.go`. Each move button id is
    `/grimm/pick/<fightID>/<turn>/<choice>`.
  - `/grimm flee` ends your active fight.
  - `/grimm status` re-posts it.
  - Menu "Grimm". Errors map to short ephemeral messages.
  - The renderer edits the public message after each turn and shows the rewards notes at the end.
- [ ] **Step 6:** `go build ./... && go vet ./... && go test ./...` (with a fresh test DB) pass.
  Commit (`feat(grimm): solo Grimm fights`).

### Task 5: Arenas

Depends on Task 4.

**Files:**
- Modify: `internal/models/models.go` (`Arena`, `ArenaStatus`, `GuildSetting.ArenasEnabled bool`
  default true via hand-edited migration, `GuildSetting.LastArenaAt *time.Time`), migration
  `diff arenas`
- Create: `internal/arenas/{arenas,spawn,loot,worker,render}.go` + tests
- Modify: `internal/commands/events/events.go` (spawn hook after the XP grant),
  `internal/commands/config/toggles.go` (add `arenas`), `internal/commands/preprod/command.go`
  (`/preprod arena`), `internal/commands/grimm/components.go` (Join button handler)

**Interfaces:**
- Consumes: `pve.Engine.Start` with `kind=arena`, `pve.OnBossDamage`, `pve.EndForArena`.
- Produces:
  ```go
  type Arena struct {
      ID uuid.UUID; CreatedAt, UpdatedAt time.Time
      GuildID, ChannelID, MessageID string
      BossType string; BossLevel int64
      MaxHealth, DamageDealt int
      Status ArenaStatus // "active" | "won" | "lost"
      EndsAt time.Time
  }
  package arenas
  const (Duration = 15 * time.Minute; Cooldown = 5 * time.Hour; SpawnChancePct = 2
         BossLevel = 20; ExpectedPlayers = 5; MinSharePct = 2)
  func MaxHealth(expectedPlayers int) int            // 1500 + 400*n
  func ShouldSpawn(s *models.GuildSetting, now time.Time, roll int) bool
  func Spawn(ctx context.Context, d *deps.Deps, guildID, fallbackChannelID string) (*models.Arena, error)
  func Join(ctx context.Context, d *deps.Deps, arenaID uuid.UUID, playerID string) (*models.PveFight, error)
  type Share struct{ PlayerID string; Damage int; Liens int64; Top bool }
  func Shares(fights []*models.PveFight, maxHealth int) []Share
  ```

- [ ] **Step 1: pure tests:**
  - `MaxHealth(5) == 3500`.
  - `ShouldSpawn` is false when `ArenasEnabled` is false, false when `LastArenaAt` was 4h59m ago,
    true at 5h with `roll < 2`, and false with `roll == 2`.
  - `Shares`: with damages `{a: 2000, b: 1400, c: 50}` and maxHealth 3500, `a` gets `100 +
    2000*1000/3500 = 671` Liens and `Top`, `b` gets 500, and `c` (under 2 %) gets nothing and
    is omitted.
- [ ] **Step 2:** Tests fail. **Step 3:** Implement:
  - **Spawn:**
    - lock the guild setting row and re-check `ShouldSpawn`;
    - set `LastArenaAt`;
    - pick a random grimm card, preferring `Limited` category ones half the time (v2 has 10 Classic and 1 Limited Grimm, no Rare);
    - insert the arena;
    - post the **public** message in the notification channel, else in the fallback channel.
      The message shows the boss name and image, the pool bar `duels.Bar(max-dealt, max)`, `Ends
      <t:..:R>`, and a `Join` button with id `/grimm/arena/join/<arenaID>`;
    - schedule the River job `arena_deadline` at `EndsAt` (unique by args).
  - **Join:** the arena must be active and not past `EndsAt`, and the player must not have
    joined yet. Then call `pve.Start(kind=arena, arena, BossType, BossLevel)`. The reply is the
    player's ephemeral fight message, which they play like a solo fight.
  - **`OnBossDamage`:**
    - lock the arena row and add the damage;
    - when `DamageDealt >= MaxHealth`, set `won`, call `pve.EndForArena(win)`, and pay loot in
      the same tx: Liens from `Shares`, card XP like a duel win per participant with a share,
      and the top contributor gets a classic box (Task 7 changes it to a Grimm box);
    - schedule a debounced message refresh (at most one edit per 5 s per arena, using an
      in-memory `time.AfterFunc` per arena id).
  - **Deadline worker:** if the arena is still active, set `lost`, call
    `pve.EndForArena(timeout)`, edit the message, no loot.
  - **Events hook:** in `OnMessage`, after the XP grant, for guild messages only, load or create
    the guild setting and, if `ShouldSpawn(setting, now, rand.IntN(100))`, call `Spawn` in a
    goroutine.
  - **`/config toggle arenas`** flips `ArenasEnabled`. **`/preprod arena`** spawns one in the
    current channel and ignores the cooldown.
- [ ] **Step 4: DB tests:**
  - `TestArenaConcurrentHits`: 10 goroutines call `OnBossDamage` with 400 each on an arena with
    max 3500 → `DamageDealt == 4000`, status `won`, and loot paid exactly once (count of Liens
    increases == number of participants with a share).
  - `TestArenaDeadlineLoses`: arena past `EndsAt` + deadline worker → `lost`, and the open fights
    finish as `timeout`.
  - `TestJoinTwiceRefused`.
- [ ] **Step 5:** `go build ./... && go vet ./... && go test ./...` (fresh DB) pass. Commit
  (`feat(arenas): server arenas against a Grimm boss`).

### Task 6: Grimm as collectibles

Depends on Task 1. It can run in parallel with Tasks 4 and 5, except for the last step.

**Files:**
- Modify: `internal/models/enums.go` (`LootBoxClassicGrimm = "classic_grimm"`, `LootBoxRareGrimm
  = "rare_grimm"`), `internal/lootbox/utils.go`, `internal/commands/boxes/open/open.go`,
  `internal/commands/shop/*`, `internal/commands/general/begin/begin.go`, a data migration,
  `internal/commands/missions/missions.go`, `internal/commands/inventory/filters.go`,
  `internal/commands/inventory/embed.go`, `internal/commands/inventory/info*.go` (Grimm label)

**Interfaces:**
- Produces: `lootbox.ClassicGrimmLootBox`, `lootbox.RareGrimmLootBox`. They use `filters.IsType(grimm)` (any Grimm, v2 has no
  Rare-category Grimm), with the Normal / Rare dice respectively.
- Produces: `models.LootBoxType` values usable in `lootbox.Grant`-style inserts.

- [ ] **Step 1: tests:**
  - Grimm boxes only ever pick grimm cards (same 200-pick pattern as Task 1).
  - Hunt start refuses a character card and mission start refuses a grimm card. Test the pure
    check `missions.cardAllowed(kind, def *cards.Card) bool`.
  - The inventory filter `type=grimm` matches only grimm cards.
- [ ] **Step 2:** Tests fail. **Step 3:** Implement:
  - **Opening boxes:** `/open` lists and opens the two new box types like the others.
  - **Shop:** add two items in the same style as the existing box items: Classic Grimm box for
    Liens at the classic box price, and Rare Grimm box for gold stars at the special box price.
  - **`/begin`:** grants one `classic_grimm` box.
  - **Data migration:** a hand-written goose SQL file after the latest migration. It inserts one
    `classic_grimm` loot box for every existing player. Copy the `loot_boxes` column list from
    the models.
  - **`/inventory`:** new option `type` with choices `characters` / `grimm`.
  - **`/info` and inventory rows:** prefix `🐺` for grimm cards.
  - **Missions and hunts:** apply `cardAllowed` with the messages "Hunts are for Grimm, send a
    character on /mission." and "Missions are for characters, send a Grimm on /hunt.".
- [ ] **Step 4:** Once Task 5 has landed, the arena top contributor gets a `classic_grimm` box
  instead of a classic one.
- [ ] **Step 5:** `go build ./... && go vet ./... && go test ./...` pass. Commit
  (`feat(grimm): Grimm boxes, starter Grimm, hunts take Grimm`).

### Task 7: Docs

- [ ] Update `docs/index.md` (the `/grimm` commands, arenas, Grimm boxes, hunts take Grimm, the
  `/config toggle` arenas option) and tick the "Later" items in `docs/ROADMAP.md`. Commit.

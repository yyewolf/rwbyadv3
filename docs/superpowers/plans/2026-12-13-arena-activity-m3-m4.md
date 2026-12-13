# Arena Activity milestones 3–4 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Real arenas in the Activity: the Join button launches it, the instance's guild picks the active arena, damage feeds the persisted pool, wins pay the existing loot, and the chat arena fight is gone; cards carry an optional `kind`/`look`.

**Architecture:** `internal/arenas` gains DB-only functions (enter, load, flush) that the live hub calls through its `Store` port; the live `Fight` learns an arena mode (pool from the row, clock from `EndsAt`, no round reset). An `internal/activities` client validates Activity instances against Discord's API. The www Activity page asks `/apis/arena/state` first, then plays the arena or offers practice.

**Tech Stack:** Go, ant ORM, River, disgo v0.20.0, gorilla/websocket, SvelteKit (Svelte 5), yaml.v3.

**Spec:** `docs/superpowers/specs/2026-12-13-arena-activity-design.md` (§3, §4, §4a, §5, §6, §7, milestones 3–4). Milestones 1–2 (plan `2026-12-13-arena-activity-m1-m2.md`) are on `main`.

## Global Constraints

- Server-authoritative: no client-reported damage, positions or cooldowns are trusted.
- `internal/arenas/live` must not import any `github.com/yyewolf/rwbyadv3/web/...` package (check: `go list -deps ./internal/arenas/live | grep rwbyadv3/web` prints nothing).
- Every flush runs under the arena row lock (`ForUpdate`) and re-checks `Status`; damage after the end is dropped; `payLootTx` runs only on the transition to `won`.
- The deadline job stays the only one that marks a loss; the hub stops accepting damage once `EndsAt` has passed.
- `MaxHealth` grows by the per-player amount the first time a player *deals damage* (not on connection), except for the arena's very first hitter; it never shrinks.
- No player cap. The page loads nothing from outside its origin.
- DB tests use `TEST_DATABASE_URL` and skip without it. Go commands run with `GOFLAGS=-p=2 GOMAXPROCS=4`.
- Commit messages: conventional (`feat(arenas): …`). Never commit `.env`.

## Review Focus

1. A player opens the Activity in a channel of a guild with no arena, or in a DM: the page offers practice, never an error. (Task 6 test `TestStateNoArena`, Task 7 lobby.)
2. The deadline passes while players are mid-fight: damage after `EndsAt` never reaches the pool, and the page shows the defeat screen. (Task 2 `TestFlushAfterEndsAtDropped`, Task 3 `TestArenaClockStopsDamage`.)
3. Two flushes race the pool to zero (fight flush and a late one): loot is paid once. (Task 2 `TestFlushPaysLootOnce`.)
4. The bot restarts during an arena: the fight is rebuilt from the row, past hitters do not grow the pool again, players' damage keeps counting. (Task 3 `TestArenaRebuildKeepsHitters`, Task 6 `TestArenaRoomRebuildsFromStore`.)
5. A forged instance id, or one the player is not in: refused, no arena joined. (Task 1 `TestInstanceUserNotIn`, Task 6 `TestArenaRefusesForeignInstance`.)

---

### Task 1: Activity instance client

**Files:**
- Create: `internal/activities/instance.go`, `internal/activities/instance_test.go`

**Interfaces:**
- Produces:
  - `type Instance struct { ID, GuildID, ChannelID string; Users []string }`
  - `type Client struct { BaseURL, AppID, Token string; HTTP *http.Client }` (`BaseURL` defaults to `https://discord.com/api/v10`, `HTTP` to a 5 s-timeout client)
  - `func (c *Client) Instance(ctx context.Context, instanceID string) (*Instance, error)` — `GET {BaseURL}/applications/{AppID}/activity-instances/{instanceID}` with `Authorization: Bot {Token}`; JSON `{instance_id, location: {guild_id, channel_id}, users: [string]}`.
  - `var ErrNoInstance = errors.New("activities: no such activity instance")` for 404.
  - `func (i *Instance) Has(userID string) bool`

- [ ] **Step 1: Tests** with `httptest.Server`: `TestInstanceParses` (asserts path `/applications/42/activity-instances/i-1`, header `Bot tok`, returns guild `"g1"`, channel `"c1"`, users `["u1","u2"]`; `Has("u2")` true), `TestInstanceNotFound` (404 → `errors.Is(err, ErrNoInstance)`), `TestInstanceUserNotIn` (`Has("u3")` false), `TestInstanceRejectsBadID` (an id with `/` or `..` returns an error without any request).
- [ ] **Step 2: Run** `go test ./internal/activities/` — FAIL.
- [ ] **Step 3: Implement.** Escape the id with `url.PathEscape`; refuse ids not matching `^[A-Za-z0-9_-]{1,64}$`. Non-2xx other than 404 → error with the status.
- [ ] **Step 4: Run** — PASS. **Commit** `feat(activities): Discord activity instance client`.

### Task 2: Arena persistence for the Activity

**Files:**
- Modify: `internal/arenas/arenas.go` (pool constants, `MaxHealth`), `internal/arenas/spawn.go` (spawn uses `MaxHealth()`), `internal/arenas/worker.go` (`Deadline` finishes rows directly)
- Create: `internal/arenas/activity.go`, `internal/arenas/activity_db_test.go`
- Modify tests: `internal/arenas/arenas_test.go`, `internal/arenas/arena_db_test.go`

**Interfaces:**
- Produces (all take `*models.DB`, never `deps.Deps`):
  - `const PoolBase = 9000`, `const PoolPerPlayer = 5000`; `func MaxHealth() int` returns `PoolBase` (the `expectedPlayers` parameter and `ExpectedPlayers` go away).
  - `var ErrNoSelectedCard = errors.New("arenas: pick a card with /select first")`
  - `type ArenaState struct { ID uuid.UUID; BossType string; BossLevel int64; MaxHealth, DamageDealt int; Status models.ArenaStatus; EndsAt time.Time; Damage map[string]int }` (`Damage`: per player id, from the arena's `PveFight.BossDamage`)
  - `func ActiveForGuild(ctx context.Context, db *models.DB, guildID string) (*models.Arena, error)` — the arena with `Status = active` and `EndsAt > now`; `nil, nil` when none.
  - `func NextArenaAt(ctx context.Context, db *models.DB, guildID string) (*time.Time, error)` — `LastArenaAt + Cooldown`, nil when arenas are off or none ever ran.
  - `func LoadArena(ctx context.Context, db *models.DB, arenaID uuid.UUID) (*ArenaState, error)`
  - `func Enter(ctx context.Context, db *models.DB, arenaID uuid.UUID, playerID string) (*models.PveFight, error)` — `ErrArenaOver` if not active or past `EndsAt`; `ErrNoSelectedCard` if the player has no selected card; returns the player's existing row for this arena if any, else inserts `PveFight{PlayerID, CardID: selected card, Kind: arena, ArenaID, Status: active}` (`Fighters`, `Seed`, `Choices` empty).
  - `type FlushResult struct { Status models.ArenaStatus; MaxHealth, DamageDealt int; Shares []Share }` (`Shares` only when this flush won)
  - `func Flush(ctx context.Context, db *models.DB, arenaID uuid.UUID, damage map[string]int, grow int) (*FlushResult, error)` — one transaction: lock the arena row; if `Status != active` or `now >= EndsAt`, change nothing and return the row's status; else `ant.Inc` each player's `PveFight.BossDamage` (rows of that arena and player; a player without a row is skipped), add the sum to `DamageDealt`, add `grow × PoolPerPlayer` to `MaxHealth`; at `DamageDealt >= MaxHealth` set `won`, finish the arena's rows and call `payLootTx`. Calls `ScheduleRefresh` after commit when anything changed.
  - `func finishArenaFightsTx(ctx, tx *models.DB, arenaID uuid.UUID, result models.PveResult) error` — sets `Status = finished`, `Result` on the arena's active rows with a plain update (no PvE engine: Activity rows have no `Fighters`). `Deadline` uses it with `PveResultTimeout` instead of `e.EndForArena`.

- [ ] **Step 1: Tests** (`activity_db_test.go`, reuse the setup helpers of `arena_db_test.go`):
  - `TestEnterCreatesThenReuses` — two `Enter` calls return the same row id; one row in the table.
  - `TestEnterNoSelectedCard` — `errors.Is(err, ErrNoSelectedCard)`.
  - `TestEnterOverArena` — `EndsAt` in the past → `ErrArenaOver`.
  - `TestFlushAddsDamageAndGrowth` — pool 9000, flush `{a: 100, b: 50}` with `grow 1` → `DamageDealt 150`, `MaxHealth 14000`, a's row `BossDamage 100`.
  - `TestFlushWinsAndPays` — damage reaching `MaxHealth` → `Status won`, rows `finished`/`win`, the top share's player gained Liens and owns one classic Grimm box, `len(res.Shares) > 0`.
  - `TestFlushPaysLootOnce` — a second flush after the win returns `Status won`, changes nothing, pays nothing more.
  - `TestFlushAfterEndsAtDropped` — `EndsAt` past, status still active → no change, returns `active`.
  - `TestActiveForGuildAndNext` — none → `nil, nil`; an active one is returned; a lost one is not; `NextArenaAt` = `LastArenaAt + 5h`.
  - Update `TestMaxHealth` to `MaxHealth() == 9000`.
- [ ] **Step 2: Run** `go test ./internal/arenas/` — FAIL.
- [ ] **Step 3: Implement** in `activity.go`; adjust `spawn.go`, `worker.go`, existing tests.
- [ ] **Step 4: Run** `go test -race ./internal/arenas/` with `TEST_DATABASE_URL` — PASS. **Commit** `feat(arenas): enter, load and flush arenas for the Activity`.

### Task 3: Arena mode for the live fight

**Files:**
- Modify: `internal/arenas/live/fight.go`, `internal/arenas/live/boss.go`, `internal/arenas/live/snapshot.go`
- Test: `internal/arenas/live/fight_test.go`

**Interfaces:**
- Consumes: nothing new.
- Produces:
  - `Options` gains `Pool *Pool`: `type Pool struct { MaxHP, Dealt float64; Hitters []string; TimeLeft float64 }`. With a pool the fight is in **arena mode**: boss `MaxHP`/`HP` = `MaxHP` / `MaxHP − Dealt`; `hitOnce` starts with `Hitters` (so growth only counts new hitters, and the first hitter of a fresh arena does not grow it); `timeLeft = TimeLeft`. No pool keeps today's practice/round behaviour.
  - `Fighter` gains `Dealt float64` (shown damage on rejoin after a restart).
  - `func (f *Fight) TakeGrowth() int` — pool growths since the last call (each one adds `bossHPPerPlayer` locally).
  - `func (f *Fight) SetPool(maxHP, dealt float64)` — the database's truth after a flush: boss `MaxHP = maxHP`, `HP = max(0, maxHP − dealt)` (does not change `phase`).
  - `func (f *Fight) End(won bool)` — ends an arena fight: `phase` `won`/`lost`, telegraphs cleared, inputs and damage refused from then on.
  - `func (f *Fight) Over() bool` — arena mode and `phase != "fight"`.
  - `DamageSince` keeps the fractional remainder per player instead of dropping it.
  - In arena mode a finished phase never resets: the fight stays `won`/`lost`.
  - Keep `bossBaseHP`/`bossHPPerPlayer` local (Task 2 adds `arenas.PoolBase`/`PoolPerPlayer` in parallel; Task 6 makes them reference those).

- [ ] **Step 1: Tests:** `TestArenaPoolFromOptions` (MaxHP 20000, Dealt 5000 → boss HP 15000), `TestArenaGrowthOnlyNewHitters` (Hitters `["a"]`; a then b hit → `TakeGrowth() == 1`, then `0`), `TestArenaFirstHitterNoGrowth` (no Hitters; a hits → `TakeGrowth() == 0`), `TestArenaClockStopsDamage` (TimeLeft 1; step 1.1 s; a skill input deals no damage, `DamageSince` empty, phase `lost`), `TestArenaNoResetAfterEnd` (End(true); step 10 s; still `won`), `TestArenaRebuildKeepsHitters` (Hitters `["a","b"]`, a and b hit → `TakeGrowth() == 0`), `TestSetPool`, `TestDamageSinceKeepsRemainder` (two hits of 10.6 report 21 total over two calls, not 20).
- [ ] **Step 2: Run** `go test ./internal/arenas/live/` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -race ./internal/arenas/live/` — PASS. **Commit** `feat(arenas): arena mode for the live fight`.

### Task 4: Join launches the Activity; the chat arena fight goes

**Files:**
- Modify: `internal/commands/grimm/components.go` (`ArenaJoin`), `internal/arenas/spawn.go` (remove `Join`), `internal/arenas/loot.go` (remove `onBossDamage`), `internal/arenas/arenas.go` (`Install` no longer sets the hook; remove `ErrAlreadyJoined`, `ErrNotReady`; add `UseDeps`), `internal/pve/engine.go` (remove `OnBossDamage` and its branch), `internal/arenas/render.go` (copy)
- Test: `internal/arenas/arena_db_test.go` (drop tests of the removed code), `internal/arenas/render_test.go` (create)

**Interfaces:**
- Consumes: Task 2's changes to `spawn.go`/`worker.go` (land after it).
- Produces: `func UseDeps(d *deps.Deps)` — sets the deps `ScheduleRefresh`/`EditMessage` use, for a process running the game module without the bot module. `Install` calls it too.

- [ ] **Step 1: Test** `TestArenaEmbedMentionsActivity`: the active arena's embed description contains `"Press Join to fight in the Activity."`; the button label stays `Join the fight`.
- [ ] **Step 2: Run** — FAIL.
- [ ] **Step 3: Implement.** `ArenaJoin` answers `event.LaunchActivity()` (no defer before it: the launch is the interaction's response). If the arena is over (`Find` + status/`EndsAt` check), answer an ephemeral "The arena is over." instead. Remove the chat path: `arenas.Join`, `onBossDamage`, `pve.OnBossDamage` and the engine's arena branch; PvE `Kind = arena` rows are no longer created by the engine. Embed description gets the line above after the deadline line, only while active.
- [ ] **Step 4: Run** `go build ./... && go vet ./... && go test ./internal/arenas/ ./internal/pve/ ./internal/commands/...` — PASS. **Commit** `feat(arenas): Join launches the Activity; remove the chat arena fight`.

### Task 5: Card `kind` and `look`

**Files:**
- Modify: `internal/cards/parser.go` (fields), `internal/cards/look.go` (prefer data)
- Create: `cmd/cardlook/main.go`, `internal/cards/look_data_test.go`

**Interfaces:**
- Produces:
  - `Attack.Kind SkillKind \`yaml:"kind"\``; `Card.Look *Look \`yaml:"look"\``; `type Look struct { Body string \`yaml:"body"\`; Palette []string \`yaml:"palette"\` }`.
  - `AttackKind`, `BodyOf`, `PaletteOf` return the data when valid (kind ∈ melee|ranged|dash; body ∈ light|heavy|caster|ranged for characters, beast|flyer|giant for Grimm; palette exactly 4 `#rrggbb`), else the heuristic. Variants inherit the parent's `look` unless they set one.
  - `cmd/cardlook`: `go run ./cmd/cardlook -dir cards/yml [-write]` — for each top-level card YAML, adds the guessed `look:` (after `semblance:` or at the end) and each attack's `kind:` (after `name:`) when missing, using `yaml.v3` `Node` editing so comments and order survive. Without `-write` it prints the files it would change.

- [ ] **Step 1: Tests:** `TestAttackKindFromData` (`kind: dash` on "Scythe Sweep" → dash), `TestBodyAndPaletteFromData`, `TestInvalidLookFallsBack` (body `"tank"` → heuristic; palette of 3 → heuristic), `TestVariantInheritsLook`, and `TestCardlookRoundTrip` in `cmd/cardlook` (a temp YAML with a comment gains `look` and `kind`, keeps the comment, and a second run changes nothing).
- [ ] **Step 2: Run** — FAIL.
- [ ] **Step 3: Implement.** Do **not** run `-write` on `cards/yml`: the coordinator runs it in the cards submodule.
- [ ] **Step 4: Run** `go test -race ./internal/cards/ ./cmd/cardlook/` — PASS. **Commit** `feat(cards): optional kind and look in card data, cardlook tool`.

### Task 6: Hub arena rooms and the state endpoint

**Files:**
- Modify: `internal/arenas/live/hub.go`, `internal/arenas/live/store.go`, `internal/arenas/live/server.go`, `web/routes.go`, `web/options.go` (none if `WithHub` suffices), `internal/app/app.go`
- Test: `internal/arenas/live/hub_test.go`, `internal/arenas/live/store_db_test.go` (create)

**Interfaces:**
- Consumes: Task 1 `activities.Client`, `Instance`, `ErrNoInstance`; Task 2 `ActiveForGuild`, `NextArenaAt`, `LoadArena`, `ArenaState`, `Enter`, `Flush`, `FlushResult`, `Share`, `ErrArenaOver`, `ErrNoSelectedCard`; Task 3 `Pool`, `TakeGrowth`, `SetPool`, `End`, `Over`, `Fighter.Dealt`; Task 4 `arenas.UseDeps`.
- Produces:
  - `Store` gains:
    - `GuildOf(ctx, instanceID, playerID string) (string, error)` — the instance's guild id (`""` for a DM) after checking the player is in its users; `ErrForeignInstance` otherwise. In dev mode only, an instance id `dev-<guildID>` returns `<guildID>` without asking Discord.
    - `ActiveArena(ctx, guildID string) (*arenas.ArenaState, *time.Time, error)` — the active arena (nil if none) and `NextArenaAt`.
    - `Enter(ctx, arenaID uuid.UUID, playerID string) error`
    - `Flush(ctx, arenaID uuid.UUID, damage map[string]int, grow int) (*arenas.FlushResult, error)`
    - `LoadArena(ctx, arenaID uuid.UUID) (*arenas.ArenaState, error)`
    - `PlayerNames(ctx, ids []string) (map[string]string, error)` (for the end screen)
  - `NewDBStore(db *models.DB, instances *activities.Client, dev bool) Store`; `var ErrForeignInstance`.
  - `func (h *Hub) StateHandler() http.Handler` serving `GET /apis/arena/state?session=&instance=` → `200 {"arena": {"id","boss","bossName","endsAt"} | null, "nextAt": <unix seconds> | null}`; 401 for a bad session, 403 `{"error":"foreign_instance"}`.
  - Websocket query: `mode=arena&instance=<id>` or `mode=practice&room=<id>` (practice unchanged). Arena rooms are keyed `arena:<uuid>`, practice rooms `practice:<room>`.
  - New close codes: `4005` `no_arena` (no active arena for that guild), `4006` `foreign_instance`, `4010` `arena_over` (sent after the end screen).
  - New server message, sent once when an arena fight ends: `{"t":"end","won":bool,"shares":[{"name":string,"damage":int,"liens":int,"top":bool}]}` (empty `shares` on a loss).
  - Mounting: `/apis/arena/state` next to `/apis/arena/ws` in `web/routes.go` and `NewStandaloneServer`, behind `discordproxy.RequireProxy`.

- [ ] **Step 1: Tests** (fake `Store`):
  - `TestStateNoArena` — `{"arena":null,"nextAt":<unix>}`.
  - `TestArenaRefusesForeignInstance` — close `4006`, no `Enter` call.
  - `TestArenaNoArenaCloses4005`.
  - `TestArenaTwoInstancesShareRoom` — two instances of the same guild land in one fight (both rosters list both players).
  - `TestArenaFlushes` — after a hit and one flush interval (`HubOptions.FlushEvery`, 50 ms in tests) the fake saw the damage and `grow`.
  - `TestArenaWinSendsEndThenCloses` — fake `Flush` returns `won` with one share → client reads `{"t":"end","won":true,...}` then close `4010` after `HubOptions.EndScreen` (50 ms in tests).
  - `TestArenaLostWhenStoreSaysSo` — fake returns `lost` → `End(false)`, end message with `won:false`.
  - `TestArenaRoomRebuildsFromStore` — `LoadArena` with `Damage {a: 300}` → room's fight has `Hitters ["a"]`, a's `Dealt` 300.
  - `TestDBStoreArena` (DB test): `Enter`, `Flush` and `LoadArena` through `NewDBStore` round-trip.
- [ ] **Step 2: Run** — FAIL.
- [ ] **Step 3: Implement.**
  - Arena room start: `LoadArena` → `NewFight(boss Fighter{Card: cards.Cards[BossType], Level: BossLevel, IV: practiceIV, Rarity: practiceRarity}, Options{Pool: &Pool{MaxHP, Dealt, Hitters: keys of Damage with >0, TimeLeft: until EndsAt}})`.
  - On connect: `GuildOf` → `ActiveArena` → `Enter` (`ErrArenaOver` → 4010, `ErrNoSelectedCard` → 4003) → `Fighter` (+ `Dealt` from the state) → join.
  - Flush every `FlushEvery` (default 3 s) and immediately when the boss HP hits 0: `Flush(DamageSince(), TakeGrowth())`; then `SetPool`; status `won`/`lost` → `End`, send `end`, close every client with 4010 after `EndScreen` (default 8 s) and stop the room. A flush error is logged and its damage re-queued for the next flush.
  - `tuning.go`: `bossBaseHP = arenas.PoolBase`, `bossHPPerPlayer = arenas.PoolPerPlayer`.
  - `internal/app/app.go`: the Discord client is built when `bot`, `web` or `game` runs; the game module calls `arenas.UseDeps(app.deps)` and builds the store with `activities.Client{AppID: cfg.Discord.AppID, Token: cfg.Discord.Token}` and `dev = cfg.Mode == values.Dev`.
- [ ] **Step 4: Run** `go vet ./... && go test -race ./internal/arenas/... ./internal/app/ ./web/` (with `TEST_DATABASE_URL`) — PASS; `go list -deps ./internal/arenas/live | grep rwbyadv3/web` prints nothing. **Commit** `feat(arenas): arena rooms in the hub, persisted pool and loot`.

### Task 7: Activity page: arena, practice and end screen

**Files:**
- Modify: `www/src/routes/activity/+page.svelte`, `www/src/lib/activity/discord.ts`, `www/src/lib/arena/Arena.svelte`, `www/src/lib/arena/net.ts`

**Interfaces:**
- Consumes: Task 6's `/apis/arena/state` JSON, websocket query, close codes 4005/4006/4010 and the `end` message (shapes above).
- Produces: `Arena.svelte` props `{ session: ActivitySession; mode: 'arena' | 'practice'; onLeave: () => void }`.

- [ ] **Step 1:** `net.ts`: `ArenaNetOptions` gains `mode`; arena mode sends `mode=arena&instance=<instanceId>`, practice `mode=practice&room=<instanceId>`. Close reasons gain `noArena` (4005), `foreignInstance` (4006), `arenaOver` (4010), all terminal. `ServerMessage` gains `EndMsg = {t:'end'; won: boolean; shares: {name: string; damage: number; liens: number; top: boolean}[]}`.
- [ ] **Step 2:** Page: after `/apis/activity/me`, `GET /apis/arena/state?session=…&instance=…` (bearer header too). Arena → `Arena mode="arena"`. No arena → a panel "No arena is running here." plus "The next one can appear <relative time>." when `nextAt` is set, and a **Practice** button → `Arena mode="practice"`. `noArena` from the socket returns to that panel; `foreignInstance` shows "This Activity session is not yours. Relaunch it from Discord."
- [ ] **Step 3:** `Arena.svelte`: on `end`, the banner shows "Victory!" or "The boss escaped." and, on a win, the shares table (name, damage, Liens, ★ for top); `arenaOver` keeps the banner up with a "Back" button calling `onLeave`.
- [ ] **Step 4:** `discord.ts`: the dev login reads `?guild=<id>` and sets `instanceId` to `dev-<id>` (else `dev`).
- [ ] **Step 5: Run** `cd www && npm run check && npx prettier --check src && npm run build` — 0 errors, build done. **Commit** `feat(www): arena and practice in the Activity, end screen`.

## Execution order

Two agents at a time: **2 + 3**, then **1 + 5**, then **4 + 6** (6 needs 1, 2, 3; 4 needs 2), then **7** (needs 6). After 5 lands, the coordinator runs `go run ./cmd/cardlook -dir cards/yml -write` in the cards submodule, commits and pushes it there first, then bumps the submodule on `main`. Each landing on `main` ships to preprod through the rc pipeline.

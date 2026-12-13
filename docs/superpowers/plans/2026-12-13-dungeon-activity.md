# Dungeon Activity Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Dungeons become Isaac-style runs of rooms in the Discord Activity, fought with the arena's real-time combat, with v2's loot and server-side payout.

**Architecture:** The arena's live engine (`internal/arenas/live`) moves to `internal/live` and is split into a shared combat `World` (players, enemies, projectiles, telegraphs, collision through a `Solids` interface) with two modes on top: the arena `Fight` and the dungeon `Run`. Floors and room templates live in `internal/dungeons` (pure, seeded). The hub serves both modes over the same websocket; the SvelteKit client gets a dungeon view reusing the arena's input, sprites and prediction.

**Tech Stack:** Go (ant ORM, goose migrations via `go run ./cmd/migrate diff`, River jobs, disgo), SvelteKit 2 / Svelte 5 canvas client in `www`.

**Spec:** `docs/superpowers/specs/2026-12-13-dungeon-activity-design.md`

**Deviation from the spec, recorded for the owner:** spec §1 puts the arena mode in `internal/arenas/live` and the core in `internal/live`. Here both modes live in the one package `internal/live` (files `fight.go` for the arena, `run*.go` for dungeons) so the modes can share the core's unexported types without exporting the whole engine. The goal behind §1 (one engine, two modes, a fix lands in both) is unchanged.

## Global Constraints

- Work on `main`; each task is a separate commit; commits are GPG-signed (`git commit -S`) and end with `Claude-Session: https://claude.ai/code/session_01TrgPsaTNxWNeytvPmHu2en`.
- Build/test with `GOFLAGS=-p=2 GOMAXPROCS=4 GOTMPDIR=$HOME/.cache/gotmp nice -n 10`. Never clear Go caches.
- DB tests use `TEST_DATABASE_URL` on a fresh database each run.
- Never import `web/*` from `internal/*`.
- The arena's behaviour and wire protocol (`welcome`, `roster`, snapshot `s` with `b`, `end`) do not change.
- Room size: **15×9 tiles of 64 px** (960×576 world), walls included.
- Party size is exactly 1 this round.
- Floors have **8–12 rooms**; a secret room on ~50% of floors.
- Knockout ends the run and pays **half of each pickup kind, rounded down**; the boss win pays all plus a completion bonus (start: 500 Liens + 1 classic box).
- Room clear heals ~15% of max HP; enemies wait ~0.6 s after spawning before acting.
- No arms, minions or other buff loot.

## Review Focus

1. A player who disconnects mid-fight and reconnects (or the bot restarts) finds the room reset to its start, enemies respawned, health and taken pickups kept, and no pickup offered twice → tests in Task 7 (`TestRunRestoreSkipsTaken`, `TestRunRestoreResetsUnclearedRoom`).
2. `/dungeons enter` pressed twice quickly consumes one use and creates one run → test in Task 10 (`TestEnterTwiceOneRun`).
3. A run finished twice (end of fight racing the abandon job) pays once → test in Task 9 (`TestFinishTwicePaysOnce`).
4. A player standing in a door gap when doors lock is not trapped inside a wall → test in Task 6 (`TestEnterRoomPlacesPlayerInside`).
5. A floor where the seed produces no dead end far from the start still gets a boss room → test in Task 5 (`TestGenerateAlwaysHasBoss` over 500 seeds).

---

### Task 1: Move the engine to `internal/live` (done by the supervisor)

**Files:** `git mv internal/arenas/live internal/live`; update imports in `internal/app/app.go`, `internal/app/modules_test.go`, `web/routes.go`.

- [ ] `git mv`, fix imports, `go build ./... && go test ./internal/live/ ./internal/app/` pass, commit `refactor(live): move the arena engine to internal/live`.

---

### Task 2: Shared combat core (`World`, enemies, `Solids`)

**Files:**
- Create: `internal/live/world.go`, `internal/live/enemy.go`, `internal/live/solids.go`, `internal/live/world_test.go`
- Modify: `internal/live/fight.go`, `internal/live/boss.go` (becomes the boss behaviour), `internal/live/snapshot.go`, `internal/live/hub.go` (only where it touches renamed fields)
- Tests: existing `fight_test.go`, `hub_test.go` must pass; update them only for renamed unexported identifiers, never by weakening an assertion.

**Interfaces (produces):**
```go
// solids.go
type Solids interface {
	// Collide pushes a circle at p with radius r out of everything solid and
	// back inside the world. flying circles ignore pits.
	Collide(p vec, r float64, flying bool) vec
	// Blocks reports whether a shot at p hits something solid.
	Blocks(p vec) bool
	Size() (w, h float64)
}
type arenaFloor struct{} // pillars + clampToWorld, exactly today's behaviour

// enemy.go — today's boss struct renamed, plus:
type enemy struct {
	ID int; Card, Name, Body string; Palette []string
	Pos, Face vec; R, HP, MaxHP, damage, armor float64
	Behavior string // "boss", "beast", "flyer", "giant"
	Flying bool
	wake float64 // seconds before it may act (spawn delay)
	state string; timer float64; target int; charge *motion; flash float64; rot int
}
func newEnemy(id int, def *cards.Card, level int64, iv float64, rarity int, behavior string) *enemy

// world.go
type rules interface {
	fighting() bool                           // inputs and damage land only while true
	beforeHit(p *player, e *enemy)            // arena: pool growth
	afterHit(p *player, e *enemy, dmg float64) // arena: dealtSince, charge; dungeon: kills/drops
	playerDown(p *player)                     // arena: nothing; dungeon: run lost
	spawnPoint(p *player) vec                 // where (re)spawns put the player
}
type World struct {
	rng *rand.Rand
	solids Solids
	rules rules
	players, gone map[string]*player
	byID map[int]*player
	enemies []*enemy
	teles []*telegraph
	projs []*projectile
	events []event
	sent, nextID int
	ticks int64
}
func newWorld(seed int64, s Solids, r rules) *World
func (w *World) Join(f Fighter) (id int, rejoined bool)
func (w *World) Leave(playerID string)
func (w *World) Players() int
func (w *World) Input(playerID string, in Input)
func (w *World) stepCombat(dt float64) // players, projectiles, enemies, telegraphs, in that order
func (w *World) hitEnemy(p *player, e *enemy, raw float64)
func (w *World) hurtPlayer(p *player, raw float64)
func (w *World) liveEnemies() []*enemy // HP > 0, id order
```
- `telegraph` gains `src *enemy`; its damage is `src.damage * mult`.
- `projectile` gains `Hostile bool`: hostile projectiles hurt players, others hit enemies; both stop on `solids.Blocks`.
- Melee hits **every** live enemy inside the arc; a dash hits each enemy once; a semblance hits every enemy in range; a player projectile hits the first enemy it touches.
- Players are pushed out of every live enemy's circle (today: the boss's).
- Enemy AI: `stepEnemy(e, dt)` dispatches on `Behavior`; `"boss"` is today's `stepBoss`/`bossAttack`, unchanged. Other behaviours come in Task 6.
- `Fight` (arena) = `*World` + its arena fields (`pool`, `phase`, `timeLeft`, `hitOnce`, `growths`, `dealtSince`, `remainder`, `rounds`, `practice`, `bossFighter`) + `boss *enemy` (== `enemies[0]`). `Fight` implements `rules`. Its exported API (`NewFight`, `Join`, `Leave`, `Input`, `Step`, `Snapshot`, `Welcome`, `Roster`, `DamageSince`, `TakeGrowth`, `SetPool`, `End`, `Over`, `PoolEmpty`, `Players`) keeps its signatures.

- [ ] **Step 1: Write failing tests in `world_test.go`** (use a tiny test `rules` that records calls and an `arenaFloor`):
  - `TestMeleeHitsEveryEnemyInArc`: two enemies 40 px in front of the player, one behind; skill 0 (melee) hurts exactly the two in front.
  - `TestProjectileHitsFirstEnemyOnly`: two enemies in a line; a ranged skill reduces only the nearer one's HP.
  - `TestTelegraphUsesItsEnemysDamage`: two enemies with damage 10 and 40; a circle telegraph from the second hurts the player by the 40-based amount (compare against `hurtPlayer` math).
  - `TestHostileProjectileHurtsPlayer`: a `Hostile` projectile moving into the player lowers HP and is removed.
  - `TestPlayerDownCallsRules`: lethal damage calls `rules.playerDown` once.
- [ ] **Step 2:** `go test ./internal/live/ -run 'TestMelee|TestProjectile|TestTelegraph|TestHostile|TestPlayerDown'` → FAIL (undefined).
- [ ] **Step 3:** Implement the split as specified above.
- [ ] **Step 4:** `go test ./internal/live/ ./internal/app/ && go vet ./internal/live/` → PASS, including every pre-existing arena test.
- [ ] **Step 5:** Commit `refactor(live): split the combat core out of the arena fight`.

---

### Task 3: Tile grid collision

**Files:** Create `internal/live/grid.go`, `internal/live/grid_test.go`.

**Interfaces (produces):**
```go
type Tile byte
const (
	TileFloor Tile = iota
	TileWall
	TilePillar
	TilePit
	TileSpikes
	TileDecor   // drawn, no collision
	TileDoor    // solid while the grid is locked, floor otherwise
	TileCracked // solid until opened (becomes TileDoor)
)
const TileSize = 64.0
type Grid struct {
	W, H   int
	Tiles  []Tile // row-major, len W*H
	Locked bool
}
func NewGrid(w, h int) *Grid
func (g *Grid) At(tx, ty int) Tile      // out of range → TileWall
func (g *Grid) Set(tx, ty int, t Tile)
func (g *Grid) TileAt(p vec) (tx, ty int)
func (g *Grid) solid(t Tile, flying bool) bool // wall, pillar, cracked, locked door; pit unless flying
// Grid implements Solids:
func (g *Grid) Collide(p vec, r float64, flying bool) vec // circle vs solid tiles (closest-point push-out, 2 passes), then clamp inside W*TileSize × H*TileSize
func (g *Grid) Blocks(p vec) bool    // wall, pillar, cracked, locked door (pits never block shots)
func (g *Grid) Size() (w, h float64)
```
- [ ] **Step 1: Failing tests:** `TestGridCollideWall` (circle overlapping a wall tile ends tangent to it, ±0.5 px), `TestGridPitBlocksWalkersNotFlyers`, `TestGridLockedDoorIsSolid` (solid when `Locked`, passable when not), `TestGridBlocksShots` (pit false, pillar true), `TestGridCornerNoTunnel` (a circle moving 20 px/step diagonally into an inner corner never ends inside a solid tile over 100 steps).
- [ ] **Step 2:** run → FAIL. **Step 3:** implement. **Step 4:** `go test ./internal/live/ -run TestGrid` → PASS.
- [ ] **Step 5:** Commit `feat(live): tile grid collision`.

---

### Task 4: Room templates

**Files:** Create `internal/dungeons/rooms.go`, `internal/dungeons/rooms_test.go`, `internal/dungeons/rooms/*.txt` (embedded with `//go:embed rooms/*.txt`). Do not touch the old `internal/dungeons/dungeons.go` (removed in Task 11).

**Format** (one room per file):
```
roles: fight
difficulty: 2
###############
#.............#
#..P.......P..#
#......g......#
...9 rows of 15 characters...
```
Legend: `#` wall, `.` floor, `P` pillar, `~` pit, `^` spikes, `d` decoration, `g` beast spawn, `G` giant spawn, `f` flyer spawn, `B` boss spawn, `$` Liens spot, `C` chest, `A` Ambrosius, `o` offer pedestal, `x` cracked-wall marker is NOT used in templates (the floor places cracked walls). Door cells are the wall midpoints `(7,0)`, `(14,4)`, `(7,8)`, `(0,4)` and must be `#` in the file.

**Interfaces (produces):**
```go
type Role string
const (RoleStart Role = "start"; RoleFight = "fight"; RoleTreasure = "treasure"; RoleAmbrosius = "ambrosius"; RoleBoss = "boss"; RoleSecret = "secret")
const RoomW, RoomH = 15, 9
type Dir int // 0 N, 1 E, 2 S, 3 W
var DoorCells = [4][2]int{{7, 0}, {14, 4}, {7, 8}, {0, 4}}
type Room struct {
	Name       string
	Roles      []Role
	Difficulty int      // 1..3, fight rooms
	Rows       []string // RoomH rows of RoomW bytes, legend above
}
func ParseRoom(name string, data []byte) (*Room, error)
func (r *Room) Validate() error
func (r *Room) Has(role Role) bool
func Rooms() []*Room          // all embedded rooms, parsed once, sorted by Name
func RoomsFor(role Role) []*Room
```
`Validate`: exact size; every border cell `#`; the four inward door neighbours (`(7,1)`, `(13,4)`, `(7,7)`, `(1,4)`) walkable; all four connected by a BFS over walkable cells (everything except `#`, `P`, `~`); role needs: fight ≥1 of `gGf`, boss exactly one `B`, treasure ≥1 `C`, ambrosius one `A` and 2–3 `o`, secret ≥2 `$`, start no spawns.

- [ ] **Step 1: Failing tests:** `TestParseRoomOK`, `TestValidateRejects` (table: wrong width, open border, blocked door neighbour, unreachable door, boss without `B`), `TestEmbeddedRoomsValid` (every `Rooms()` entry validates; counts: ≥12 fight across difficulties 1–3 with ≥3 each, ≥2 boss, ≥1 each of start, treasure, ambrosius, secret).
- [ ] **Step 2:** run → FAIL. **Step 3:** implement parser and write the 18+ templates: vary pillars, pits, spikes and decoration so fights differ (open rooms, pillar mazes, pit islands, spike corridors). **Step 4:** `go test ./internal/dungeons/ -run 'TestParse|TestValidate|TestEmbedded'` → PASS.
- [ ] **Step 5:** Commit `feat(dungeons): room templates`.

---

### Task 5: Floor generator

**Files:** Create `internal/dungeons/floor.go`, `internal/dungeons/floor_test.go`.

**Interfaces:**
- Consumes: Task 4 (`Room`, `Role`, `Dir`, `RoomsFor`).
- Produces:
```go
type Pos struct{ X, Y int }
type FloorRoom struct {
	Index    int
	Pos      Pos
	Role     Role
	Template *Room
	Doors    [4]bool // a visible door toward that direction
	Cracked  [4]bool // a cracked wall toward the secret room
	Depth    int     // BFS distance from the start through doors
	Seed     int64   // per-room seed for enemies and loot
}
type Floor struct {
	Seed   int64
	Rooms  []*FloorRoom // Rooms[0] is the start
	Boss   int
	Secret int // -1 when none
}
func Generate(seed int64) *Floor
func (f *Floor) At(p Pos) *FloorRoom
func (f *Floor) Neighbor(i int, d Dir) *FloorRoom
```
Algorithm: `rng := rand.New(rand.NewSource(seed))`; target `n = 8 + rng.Intn(5)` rooms (start included, secret excluded); random walk/branching from (0,0) adding cells with ≤1 existing neighbour (Isaac rule) until n; doors between every pair of adjacent non-secret rooms; boss = dead end (exactly one neighbour) with greatest depth, start excluded; if no dead end, retry with the next rng draws (bounded, then fall back to the deepest room). Treasure and Ambrosius: other dead ends first, else random non-start non-boss rooms. Remaining rooms: fight. Secret (`rng.Float64() < 0.5`): an empty cell with ≥2 neighbours, none the boss; it gets no `Doors`; each neighbour gets `Cracked` toward it. Templates: fight rooms pick among `RoomsFor(RoleFight)` with `Difficulty <= 1 + Depth/2` (capped at 3); other roles pick from their list. `Seed` per room = `rng.Int63()`.

- [ ] **Step 1: Failing tests:** `TestGenerateDeterministic` (same seed → deep-equal floors), `TestGenerateRoomCount` (500 seeds: non-secret rooms in 8..12), `TestGenerateAlwaysHasBoss` (500 seeds: exactly one boss, not the start, exactly one door), `TestGenerateSpecialRooms` (exactly one treasure, one ambrosius), `TestGenerateSecret` (when present: no doors, ≥2 neighbours with `Cracked` toward it, not next to the boss; present in 35–65% of 500 seeds), `TestGenerateDoorsSymmetric`, `TestGenerateConnected` (every non-secret room reachable from the start through doors).
- [ ] **Step 2–4:** FAIL → implement → `go test ./internal/dungeons/ -run TestGenerate` PASS.
- [ ] **Step 5:** Commit `feat(dungeons): floor generator`.

---

### Task 6: Dungeon run — rooms, doors, Grimm, traps, win and loss

**Files:** Create `internal/live/run.go`, `internal/live/run_enemies.go`, `internal/live/run_tuning.go`, `internal/live/run_snapshot.go`, `internal/live/run_test.go`.

**Interfaces:**
- Consumes: Task 2 (`World`, `rules`, `enemy`, `newEnemy`), Task 3 (`Grid`, tiles), Task 5 (`dungeons.Floor`, `FloorRoom`, `Dir`, `DoorCells`).
- Produces:
```go
type Run struct {
	*World
	floor   *dungeons.Floor
	grid    *Grid
	cur     int            // current room index
	cleared map[int]bool
	seen    map[int]bool
	phase   string         // fight, won, lost
	level   int64          // the player's card level, sets the Grimm's level
	spikeT  float64        // spike cycle clock
	changed bool           // progress worth saving happened
}
func NewRun(f Fighter, floor *dungeons.Floor, saved *RunState) *Run
func (r *Run) Step(dt float64)
func (r *Run) Over() bool  // phase != fight
func (r *Run) Won() bool
func (r *Run) Snapshot(viewer string) []byte
func (r *Run) Welcome(viewer string) []byte
func (r *Run) Roster() []byte
type RunState struct { // persisted; Task 7 fills Taken
	Room    int
	Cleared []int
	HP      float64
	Taken   []models.DungeonPickup
}
func (r *Run) State() RunState
func (r *Run) TakeChanged() bool // true once after progress changed
```
(`models.DungeonPickup{ID string; Kind string; Amount int}` already exists, added by Task 9.)

Note: an enemy is killed by setting `e.dead = true` (the core's `liveEnemies` skips dead enemies and never filters by HP: the arena boss must stay hittable at 0 HP).

Rules:
- Entering a room builds its `Grid` from the template (`#`→Wall, `P`→Pillar, `~`→Pit, `^`→Spikes, `d`→Decor, else Floor); door cells with `Doors[d]` → `TileDoor`, with `Cracked[d]` → `TileCracked`; the player is placed 1.5 tiles inside the door they came through (start room: centre); every neighbour becomes `seen`.
- A fight or boss room not yet `cleared`: `grid.Locked = true`, enemies spawn on their markers with `wake = 0.6`; enemies' cards are Grimm chosen with `rand.New(rand.NewSource(room.Seed))` from Grimm cards whose body matches the marker (`g` beast, `G` giant, `f` flyer, `B` any Grimm, behaviour `"boss"`); stats via `cards.ComputeStats(def, r.level, 50, 1, 0)` (boss: rarity 2); HP = stats Health × `enemyHPScale` (boss × `bossHPScale`). Starting values in `run_tuning.go`: `enemyHPScale = 1.0`, `bossHPScale = 6.0`, `enemyDamageScale = 0.6`, `clearHeal = 0.15`, `spikePeriod = 2.0`, `spikeUp = 0.7`, `spikeDamage = 0.12` (of max HP).
- Last enemy dead → room `cleared`, `Locked = false`, heal `clearHeal × MaxHP`, event `{k:"clear"}`, `changed = true`. Boss dead → `phase = "won"`.
- Player walking into an open door tile (centre within the door cell) → go to the neighbour room in that direction.
- Behaviours (`run_enemies.go`): beast — walks at the nearest player at 110 px/s, within 90 px winds up 0.5 s (`cone` telegraph, R 90, arc 70°, mult 1.0) then lunges 0.2 s; flyer — `Flying`, keeps 220–320 px away, every 2.2 s winds up 0.6 s (`line` telegraph) then fires a hostile projectile at 260 px/s, dmg `damage × 0.8`; giant — 60 px/s, within 120 px winds up 0.8 s (`circle` R 110 on itself, mult 1.5); boss — Task 2's boss behaviour. No enemy acts while `wake > 0`. Enemies collide with the grid (`flying` for flyers).
- Spikes: up while `mod(spikeT, spikePeriod) < spikeUp`; an actor on a spike tile when they rise takes `spikeDamage × its MaxHP` once per cycle; rolling/invulnerable players and flyers are immune.
- `playerDown` → `phase = "lost"`. No respawn.
- Snapshot `{"t":"s","ph","p":[pSnap],"en":[{id,card,name,body,pal,x,y,fx,fy,r,hp,mhp,st,fl}],"tg","pr":[[x,y,owner,hostile01]],"ev","room":{"i","rows":[...9 strings using the template legend after door/cracked substitution: D door, X cracked],"locked","spk":bool},"map":[{"x","y","s":"here|cleared|seen","r":role-or-empty}]}`. `r` is the role only for non-fight roles once seen; the secret room is listed only once its cracked wall is open (Task 7). Welcome: `{"t":"welcome","v":1,"mode":"dungeon","id","tile":64,"w":960,"h":576,"skills","speed","r","roster","rollCd","semFull"}`.

- [ ] **Step 1: Failing tests** (fixed seed, a test Fighter with a real card from `cards.LoadCards("../../cards/yml")`):
  - `TestRunStartsInStartRoom` (room 0, unlocked, no enemies).
  - `TestEnterFightRoomLocksAndSpawns` (move the player through a door into a fight room: `Locked`, enemies = template spawn count, none acts during the first 0.6 s).
  - `TestEnterRoomPlacesPlayerInside` (after the transition the player's tile is Floor and not a door cell).
  - `TestClearUnlocksAndHeals` (kill all enemies via `hitEnemy`: unlocked, HP +15% of max capped, `TakeChanged()` true once).
  - `TestKnockoutLosesRun`, `TestBossKillWinsRun`.
  - `TestSpikesHurtOncePerCycle`, `TestRollingOverSpikesIsSafe`.
  - `TestFlyerCrossesPits` (a flyer's `Collide` path over a pit is not pushed back).
  - `TestMinimapFog` (start: only start + its neighbours listed; neighbours `seen`).
- [ ] **Step 2–4:** FAIL → implement → `go test ./internal/live/` PASS (arena tests included).
- [ ] **Step 5:** Commit `feat(live): dungeon runs with rooms, Grimm and traps`.

---

### Task 7: Dungeon run — pickups, chest, Ambrosius, secret room, restore

**Files:** Create `internal/live/run_loot.go`, `internal/live/run_loot_test.go`; modify `run.go`, `run_snapshot.go`, `run_tuning.go`.

**Interfaces:**
- Consumes: Task 6.
- Produces: `RunState.Taken` filled; snapshot field `"pk":[{"id","k","x","y","n"}]`; `Run.Loot() (liens int, boxes map[string]int)` (totals taken so far, for the HUD and payout).

Pickup kinds (`models.DungeonPickup.Kind`): `"liens"`, `"box:classic"`, `"box:classic_grimm"`, `"box:rare"`. IDs are deterministic: `r<room>-s<n>` for `$` spots, `r<room>-k<n>` for the n-th spawn marker's kill drop, `r<room>-c` chest, `r<room>-o<n>` offers. Amounts from `rand.New(rand.NewSource(room.Seed ^ 0x5eed))`, drawn in marker order when the room is built, so a rebuild yields the same amounts.
- Kill drop: Liens `10 + rng.Intn(31)` × (1 + 0.25 × Difficulty), dropped where the Grimm died.
- `$` spot: Liens `30 + rng.Intn(91)` × (1 + 0.25 × Difficulty); secret room × 2.
- Chest: 1–3 boxes, each `box:classic` or `box:classic_grimm` (even odds); one pickup per box kind with its count.
- Ambrosius: one offer per `o`: 50% Liens `100 + rng.Intn(351)`, 50% `1 + rng.Intn(3)` × `box:classic`; taking one removes the others (they are recorded as gone, never paid).
- Secret room: its `$` spots, plus `box:rare` with probability `rareBoxChance = 0.1`.
- Taking: a player whose circle overlaps a pickup's 20 px radius takes it; it goes into `Taken`, `changed = true`, event `{k:"pick",n:amount}`.
- Cracked wall: a melee arc, a player projectile blocked by it, or a roll into it opens it: tile → `TileDoor` (open), the secret room becomes visible on the minimap, `changed = true`. Opened cracked walls are part of `RunState` (add `Opened []string` of `"<room>-<dir>"`).
- The secret room has no `Doors`; when a neighbour's cracked wall toward it is opened, the secret room's door cell toward that neighbour is an open `TileDoor` too, so the player can walk back out.
- Restore (`NewRun(..., saved)`): place the player in `saved.Room` at its centre, HP `saved.HP`, mark `Cleared`; a non-cleared current room spawns its enemies fresh; taken pickups and the declined Ambrosius offers never reappear.

- [ ] **Step 1: Failing tests:** `TestKillDropsLiens`, `TestPickupTakenOnce`, `TestChestGivesBoxes`, `TestAmbrosiusTakingOneRemovesOthers`, `TestCrackedWallOpensOnHit` (and the minimap then lists the secret room), `TestSecretRoomDoublesLiens`, `TestRunRestoreSkipsTaken`, `TestRunRestoreResetsUnclearedRoom` (enemies back at full HP, player HP as saved), `TestPickupAmountsDeterministic` (two runs from one seed offer equal amounts).
- [ ] **Step 2–4:** FAIL → implement → `go test ./internal/live/` PASS.
- [ ] **Step 5:** Commit `feat(live): dungeon loot, special rooms and restore`.

---

### Task 8: Hub dungeon practice + client dungeon view

**Files:**
- Modify: `internal/live/hub.go` (room holds a `game` interface), `internal/live/hub_test.go`
- Create: `www/src/lib/dungeon/Dungeon.svelte`, `www/src/lib/dungeon/drawRoom.ts`, `www/src/lib/dungeon/minimap.ts`, `www/src/lib/dungeon/types.ts`
- Modify: `www/src/lib/arena/net.ts` (generic connect params), `www/src/lib/arena/predict.ts` (collision callback), `www/src/routes/activity/+page.svelte` (lobby button "Dungeon practice")

**Interfaces:**
```go
// hub.go
type game interface {
	Join(Fighter) (int, bool)
	Leave(playerID string)
	Input(playerID string, in Input)
	Step(dt float64)
	Snapshot(viewer string) []byte
	Welcome(viewer string) []byte
	Roster() []byte
}
```
- `room.game game` replaces `room.fight` for the generic paths; arena code keeps a typed `room.fight *Fight` (nil in dungeon rooms) for flushes.
- `mode=dungeon-practice`: room id `dungeon-practice:<playerID>`, a `Run` from `dungeons.Generate(time.Now().UnixNano())` and the player's `Fighter`, no persistence. When the run is over the room sends `{"t":"end","mode":"dungeon","won":bool,"liens":n,"boxes":{kind:n},"practice":true}`, holds it `EndScreen`, then closes with `4011 "run_over"`.
- Client: `ArenaNet` accepts `params: Record<string,string>` instead of arena-only options (arena call sites updated); `predict.ts` takes `collide(x, y, r): {x, y}` (arena passes today's pillar/boss/walls logic, dungeon passes tile collision mirroring `Grid.Collide`). `Dungeon.svelte` reuses `InputController`, sprites and the HUD pieces; draws tiles from `room.rows` (walls, pillars, pits, spikes up/down, decoration, doors open/locked, cracked), enemies with `drawGrimm`, pickups, chest, Ambrosius, offers; the minimap top-right (here = bright, cleared = filled, seen = outlined, role icons for treasure/ambrosius/boss/secret); room change = camera slide 0.25 s; HUD adds Liens and boxes so far; end screen with loot kept and a Close button (`sdk.close` when inside Discord).

- [ ] **Step 1: Failing Go test** `TestHubDungeonPractice` in `hub_test.go`: connect with `mode=dungeon-practice`, read `welcome` with `"mode":"dungeon"`, then a snapshot with a `room` and `map`.
- [ ] **Step 2–4:** FAIL → implement hub → `go test ./internal/live/` PASS.
- [ ] **Step 5: Client:** implement; `npm run check -w www` and `npm run lint -w www` and `npm run build -w www` pass; `npm run shots -w www` if it covers the activity route (the supervisor checks screenshots).
- [ ] **Step 6:** Commit `feat: dungeon practice in the Activity`.

---

### Task 9: Run rows and payout

**Files:**
- Modify: `internal/models/models.go` (`Dungeon` fields), `internal/models/enums.go` (`DungeonStatus`)
- Create: migration via `go run ./cmd/migrate diff dungeon_runs` (check the generated SQL), `internal/dungeons/payout.go`, `internal/dungeons/payout_test.go`, `internal/dungeons/run_db.go`, `internal/dungeons/run_db_test.go`

**Interfaces:**
```go
// models (plain struct stored as jsonb; Task 6 uses it too)
type DungeonPickup struct { ID string `json:"id"`; Kind string `json:"kind"`; Amount int `json:"amount"` }
type DungeonStatus string
const (DungeonActive DungeonStatus = "active"; DungeonWon = "won"; DungeonLost = "lost")
type Dungeon struct {
	ID uuid.UUID; CreatedAt, UpdatedAt time.Time
	PlayerID string; Seed int64
	Status DungeonStatus        // default active
	GuildID, ChannelID string
	CardID uuid.UUID
	Room int; HP float64
	Cleared []int               // jsonb
	Opened []string             // jsonb
	Taken []DungeonPickup       // jsonb
	LastSeenAt time.Time
	EndedAt *time.Time
}
// internal/dungeons
type Reward struct { Liens int64; Boxes map[models.LootBoxType]int; Won bool }
const BonusLiens = 500
func Payout(taken []models.DungeonPickup, won bool) Reward
func Save(ctx context.Context, db *models.DB, id uuid.UUID, room int, hp float64, cleared []int, opened []string, taken []models.DungeonPickup) error // also LastSeenAt = now; no-op on non-active rows
// Task 9 runs before Task 6: it must not import internal/live.
func Finish(ctx context.Context, db *models.DB, id uuid.UUID, won bool) (*Reward, error) // nil, nil when the row is not active
func ActiveRun(ctx context.Context, db *models.DB, playerID string) (*models.Dungeon, error) // nil when none
```
- `Payout`: sum per kind; lost → each kind halved, rounded down; won → all, plus `BonusLiens` and one `LootBoxClassic`. Kinds map `box:classic`→`LootBoxClassic`, `box:classic_grimm`→`LootBoxClassicGrimm`, `box:rare`→`LootBoxRare`.
- `Finish`: one transaction, row `FOR UPDATE`, only if `Status == active`: set status and `EndedAt`, add Liens (`tx.UpdatePlayer(... ant.Inc(&models.Players.Liens, n))`), insert one `LootBox` row per box, card XP `20 × len(Cleared)` through the same helper the arena uses (export a thin wrapper in `internal/arenas` if it is unexported).
- Migration: old rows (no status) are deleted and each owner gets `dungeons_left + 1` (capped at `MaxDungeons`) — hand-edit the generated migration for this.
- A partial unique index: one `active` run per player.

- [ ] **Step 1: Failing tests:** `TestPayoutWin`, `TestPayoutLossHalvesRoundingDown` (3 Liens pickups 101+50+0 → 75; 1 classic box → 0; 3 grimm boxes → 1), DB tests `TestFinishPaysOnce`, `TestFinishTwicePaysOnce`, `TestSaveIgnoresFinished`, `TestOneActiveRunPerPlayer` (second insert violates the index).
- [ ] **Step 2–4:** FAIL → implement → `go test ./internal/dungeons/ ./internal/models/` with `TEST_DATABASE_URL` PASS.
- [ ] **Step 5:** Commit `feat(dungeons): run rows and payout`.

---

### Task 10: Real runs end to end

**Files:**
- Modify: `internal/commands/dungeons/create.go`, `internal/live/hub.go`, `internal/live/store.go`, `internal/live/hub_test.go`, `internal/app/app.go`, `internal/app/modules_test.go` (fake store), `www/src/routes/activity/+page.svelte`, `www/src/lib/dungeon/Dungeon.svelte`
- Create: `internal/dungeons/result.go` (River job), `internal/commands/dungeons/create_db_test.go`

**Interfaces:**
```go
// live.Store gains
ActiveRun(ctx context.Context, playerID string) (*models.Dungeon, error)
RunFighter(ctx context.Context, run *models.Dungeon) (Fighter, error) // the run's card, ErrNoSelectedCard if it no longer belongs to the player
SaveRun(ctx context.Context, id uuid.UUID, st RunState) error
FinishRun(ctx context.Context, id uuid.UUID, won bool) (*dungeons.Reward, error)
// internal/dungeons
type DungeonResultArgs struct{ RunID uuid.UUID `json:"run_id"` } // Kind "dungeon_result"
func RegisterWorkers(d *deps.Deps)                                  // bot module
```
- `/dungeons enter`: in one transaction with the player's limits row `FOR UPDATE`: an active run → answer `LaunchActivity()` (no use consumed); no selected card → ephemeral "pick a card with /select first"; no uses left → today's message; else decrement, insert the run (seed `rand.Int63()`, guild, channel, selected card id, `LastSeenAt` now), answer `LaunchActivity()`.
- Hub `mode=dungeon`: `ActiveRun` for the session's player (none → close `4012 "no_run"`); room id `dungeon:<run id>`; `NewRun` from `dungeons.Generate(run.Seed)` and the saved state; each tick after `Step`, outside the room lock, `TakeChanged()` → `SaveRun`; when `Over()`: `FinishRun`, end message `{"t":"end","mode":"dungeon","won","liens","boxes"}`, `EndScreen`, close `4011 "run_over"`; a connect also refreshes `LastSeenAt` via `SaveRun`.
- `FinishRun` (dbStore) calls `dungeons.Finish`, then inserts `DungeonResultArgs` with the River client passed to `NewDBStore` (new parameter `jobs *river.Client[pgx.Tx]`; nil in tests skips it). The worker posts in the run's channel: "**{name}** cleared {n} rooms and {won? "beat the boss" : "was knocked out"}: {liens} Liens, {boxes}." Skip silently when there is no Discord client.
- `/apis/arena/state` adds `"dungeon": {"id","left"} | null` (the player's active run and dungeons left). The Activity page: an active run → open `Dungeon` with `mode=dungeon` straight away (priority over the arena); otherwise the lobby as today plus a line "Dungeons: N left — use /dungeons enter".

- [ ] **Step 1: Failing tests:** `TestEnterTwiceOneRun` (two concurrent enter handlers through the DB helper: one run, one use consumed), `TestEnterResumesActiveRun`, `TestHubDungeonRunSavesAndFinishes` (fake store: a won run calls `FinishRun` once and closes with 4011), `TestHubDungeonNoRun` (4012).
- [ ] **Step 2–4:** FAIL → implement → `go test ./internal/live/ ./internal/commands/dungeons/ ./internal/app/ ./internal/dungeons/` PASS; `npm run check -w www && npm run build -w www` PASS.
- [ ] **Step 5:** Commit `feat: dungeon runs launch the Activity`.

---

### Task 11: Abandon job and removing the old dungeon

**Files:**
- Create: `internal/dungeons/abandon.go`, `internal/dungeons/abandon_db_test.go`
- Modify: `internal/app/cleanup.go` or the dungeons worker registration (periodic every 10 min), `.gitmodules`, `Dockerfile`, `web/routes.go`, CI workflows if they mention `dungeons`
- Also: `www/src/routes/dungeons/` (the old page's shell) and the links to it in `www/src/routes/+page.svelte`, `redirect/` and `landing/error/` (point them at nothing or drop them); `internal/commands/dungeons/link.go` if only the old page used it. Task 10 rewrites `create.go`: leave its command handler alone here.
- Delete: `dungeons` submodule (`git submodule deinit -f dungeons && git rm -f dungeons`), `web/dungeons/`, `internal/dungeons/dungeons.go`, `internal/maze/` (if unused), the dungeon-only loots in `internal/loots` (`exit.go`; keep what `daily` uses)

- `AbandonArgs` (Kind `dungeon_abandon`), periodic 10 min: every `active` run with `LastSeenAt < now − 30 min` → `Finish(lost)` + result job. (The spec's "still active at the next limit reset" is covered: a run idle that long is idle ≥ 30 min.)
- [ ] **Step 1: Failing test** `TestAbandonFinishesIdleRuns` (one idle 31 min → lost and paid half; one seen 5 min ago → untouched).
- [ ] **Step 2–4:** FAIL → implement → PASS; `go build ./... && go vet ./...` PASS; `docker build` is not run locally (CI builds it), but `grep -rn dungeons Dockerfile .github` shows no reference to the removed submodule.
- [ ] **Step 5:** Commit `feat(dungeons): abandon idle runs, remove the old dungeon page`.

---

### Task 12: Content and balance (supervisor + one agent)

- [ ] More fight templates (≥ 20 total, ≥ 5 per difficulty), a third boss room.
- [ ] `TestRunBalance` in `internal/live/run_test.go`: with a level-20 Ruby-like card, a level-matched beast dies in 3–8 uses of skill 0; a beast's lunge takes 5–15% of the player's max HP. Tune `run_tuning.go` until it passes.
- [ ] Commit `feat(dungeons): more rooms and first balance pass`.

# Dungeon Activity: design

Date: 2026-12-13
Status: draft for the owner's review. Builds on the arena Activity
(`2026-12-13-arena-activity-design.md`, M1–M4 done and on preprod).

## Intent

The arena Activity works and feels right. Dungeons are next: today's v3 dungeon is a separate web
page (the `dungeons` submodule) with a 15×15 maze holding only Liens and an exit, and its end call
pays whatever loot ids the page sends. v2's dungeon had more to find (Liens, enemies, boxes, a
secret room, Ambrosius's choice) but was a turn-by-turn grid with no real fighting.

The owner wants dungeons **closer to v2 in content and closer to the arena in feel**: a run is a
string of rooms in the spirit of The Binding of Isaac, fast-paced and combat-driven, fought with the
arena's real-time controls, with a minimap under fog of war. It is no longer a maze.

## Goals

1. **Launch from Discord:** `/dungeons enter` opens the Activity in the channel and starts (or
   resumes) the player's run. Runs still cost one of the player's dungeon uses (3 per reset,
   `player_limits.dungeons_left`).
2. **Rooms, not a maze:** a floor of about 8–12 rooms on a grid, connected by doors. Fight rooms
   lock their doors until every Grimm in them is dead.
3. **Arena combat:** the same controls and rules as the arena (move, card skills, roll, semblance,
   knockouts), against packs of small Grimm with their own short telegraphed attacks.
4. **v2's loot, minus buffs:** Liens (from Grimm and cleared rooms), classic boxes (treasure room),
   Ambrosius's room (pick one of 2–3 offers), a secret room behind a wall with better loot. No arms
   or minions: v3 has no buffs yet.
5. **Scenery and traps:** rooms have pillars, pits, spike traps and decoration that change how
   fights play.
6. **Minimap with fog of war:** rooms appear once the player is next to them; special rooms show
   their icon once seen.
7. **Stakes:** a knockout ends the run and the player keeps **half** of what they picked up; beating
   the boss room pays everything plus a **completion bonus**.
8. **Server-authoritative:** the server simulates the run and records every pickup; the client only
   sends inputs. Nothing the page claims is paid.
9. **Party-ready, solo for now:** the run is built as a party (a room with players), but only
   parties of one are allowed this round.

## Non-goals (this round)

- Parties of more than one (the model allows it; joining someone's run is not built).
- Arms, minions or any buff loot.
- Several floors per run, shops, keys, items that change the player's stats mid-run.
- Hand-drawn art: the procedural pixel bodies and simple tile drawing stay, as in the arena.
- Dungeons outside the Activity (the old web page goes away).

## Anti-goals

- A run a client can cheat: no client-reported pickups, kills, damage or positions are trusted.
- Two copies of the combat rules: arena and dungeon must share one engine, so a balance fix lands in
  both.
- Losing a run's loot on a bot restart: pickups are saved as they happen.
- Long, slow runs: a room is 20–40 s, a run under 10 minutes.
- Rooms that feel samey: layouts are hand-made, not noise.

## Constraints

- Everything the arena design lists still holds: Discord's proxy and CSP, bearer sessions, no
  cookies, the proxy signature headers being optional (preprod's proxy sends none), trunk on `main`,
  rc → preprod, never prod without the owner.
- Same stack: Go monolith, `internal/arenas/live` hub and fight, SvelteKit `www` with the canvas
  client in `www/src/lib/arena/`, ant ORM, goose migrations.
- The current `dungeons` table (`id`, `player_id`, `seed`) and `player_limits.dungeons_left /
  dungeons_reset_at` exist; the limit logic (3 per reset) stays as it is.
- Box rewards use the existing `loot_boxes` rows (`LootBoxClassic`, `LootBoxClassicGrimm`).

## Approaches

**The fight engine**

- **A. A shared core with arena and dungeon as modes (chosen).** Split `internal/arenas/live` into
  a combat core (players, skills, roll, semblance, projectiles, telegraphs, knockouts, collisions,
  the hub's rooms, clients and websocket plumbing) and per-mode rules: the arena mode keeps its boss,
  pool, flushes and end screen; the dungeon mode adds rooms, doors, enemy packs, traps and pickups.
  Costs a refactor first; the arena's existing tests guard it.
- **B. Copy the arena package and fork it.** Faster to start, but the combat rules drift and every
  fix is made twice. Rejected.
- Running the run in the browser and checking it afterwards was dropped: it reopens the "page
  claims its loot" hole.

**Where room layouts come from**

- **A. Hand-made room templates, procedural floor (chosen).** Each room is a small text grid in the
  repo (walls, pillars, pits, spikes, scenery, enemy spawns); the generator lays out the floor and
  picks which template fills each room. Easy to add rooms and tune each one.
- **B. Fully procedural rooms.** Endless, but samey and hard to make fun. Rejected.

The owner picked A and A.

## Design

### 1. Package layout

- `internal/live` (new): the combat core moved out of `internal/arenas/live`. A `World` holds the
  players, enemies, projectiles, telegraphs, events and the room's solid geometry; it steps the
  players' movement, rolls, skills, semblance, knockouts and projectile hits, and calls a `Mode` for
  everything else. The hub (rooms, clients, websocket, reconnect, protocol version) moves here too,
  parameterised by mode.
- `internal/arenas/live` keeps only the arena mode: the boss, its patterns, the pool, flushes and the
  end screen, built on the core. Its behaviour and wire protocol stay as they are; its tests move
  with the code they test and keep passing.
- `internal/dungeons` is rewritten: floor generation, room templates, the dungeon mode (doors,
  enemies, traps, pickups, run end) and persistence. The old maze and `internal/maze` usage go.
- Enemies generalise the boss: an enemy has a card (a Grimm), stats from `ComputeStats`, a radius, a
  body, and a behaviour. The arena boss becomes one enemy with the boss behaviour; dungeon Grimm get
  lighter behaviours (§4).
- Collision moves from the arena's rectangle bounds to a tile grid of solids, so pillars, walls and
  pits block movement (pits block walking, not projectiles; rolls do not cross pits).

### 2. The floor

- A floor is a grid of rooms, laid out by a seeded random walk from the start room, as Isaac does:
  **8–12 rooms**, each room linked to its grid neighbours by doors where both exist.
- Room roles, placed after the walk:
  - **start**: empty, no enemies, doors open.
  - **fight**: most rooms; enemies spawn when the player enters, doors lock until they are dead.
  - **treasure** (1): no enemies, a chest with classic boxes.
  - **Ambrosius** (1): no enemies, an NPC offering 2–3 choices; picking one takes it, the others
    vanish.
  - **boss** (1): the dead-end room farthest from the start; a bigger Grimm (arena boss behaviour,
    scaled down) and its pack. Beating it ends the run as a win.
  - **secret** (0–1, ~50% of floors): placed next to at least two rooms with no visible door; a
    cracked-wall tile on a neighbour's side opens when the player rolls into it or hits it with a
    skill. Better loot than treasure (more Liens, a chance of a rare box).
- The seed is the `dungeons.seed` column: the same seed always yields the same floor, rooms,
  enemies and loot amounts, so a run can be rebuilt after a restart.

### 3. Room templates

- Text files under `internal/dungeons/rooms/` (embedded with `go:embed`), one room per file, a
  fixed room size (e.g. 15×9 tiles; the exact size is the builder's call, it must fit the arena
  canvas's world size). Legend, at least:
  `#` wall, `.` floor, `P` pillar, `~` pit, `^` spike trap, `d` decoration (no collision),
  `g` small Grimm spawn, `G` heavy Grimm spawn, `f` flyer spawn, `B` boss spawn, `$` Liens spot,
  `C` chest, `A` Ambrosius. Doors are not drawn: the four wall midpoints become doors when the floor
  has a neighbour there.
- A header line tags each template with the roles it can fill (`fight`, `boss`, `treasure`, …) and
  an optional difficulty. Fight templates are picked by distance from the start (farther = harder).
- A test parses every template and checks it: closed walls, the door cells free, every spawn on
  floor, at least one path from every door to every other door.
- Start with about 12 fight templates, 2 boss, and one each of start, treasure, Ambrosius and
  secret. The owner adds more later.

### 4. Enemies and traps

- **Grimm** come from the cards library (`cards.CardTypeGrimm`), stats from `ComputeStats` at a
  level derived from the player's card level (±2, the builder tunes it), body from the card's `look`
  (`beast | flyer | giant`).
- Behaviours by body (all telegraphed, shorter than the arena boss's, tuned in playtests):
  - **beast**: walks at the player, a short lunge after a ~0.5 s wind-up.
  - **flyer**: keeps its distance, fires a slow projectile after a wind-up; ignores pits.
  - **giant**: slow, a ground slam circle after a ~0.8 s wind-up.
  - **boss**: the arena boss's patterns, on a smaller health pool.
- A room's enemies all spawn when the player crosses the door; they wait ~0.6 s (spawn animation)
  before acting, so entering is never an instant hit.
- **Spike traps** cycle up and down on a fixed rhythm shown on the tile; up spikes hurt whoever
  stands on them, players and walking Grimm alike. Rolling over them is safe.
- **Pits** block walking; flyers cross them.

### 5. Pickups and rewards

- **Liens**: each Grimm killed drops a Liens pickup (amount from the seed, scaled by room
  difficulty); `$` spots in templates hold Liens too. Walking over a pickup takes it.
- **Chest** (treasure room): 1–3 classic boxes (`LootBoxClassic` or `LootBoxClassicGrimm`, even
  odds), as v2's Ambrosius and character boxes did.
- **Ambrosius**: 2–3 offers from {Liens 100–450, 1–3 classic boxes}, as v2. The player walks to an
  offer's pedestal and confirms; the others vanish.
- **Secret room**: Liens ×2 compared with a fight room, and a small chance (builder's call, ~10%) of
  a rare box.
- **Completion bonus** on beating the boss: a fixed Liens bonus plus one classic box (tuned in
  playtests).
- **Every pickup is recorded server-side** in a `dungeon_pickups`-style record (or JSONB on the run
  row, builder's call) as it happens, in the run's own table, not paid yet.
- **Paying out** happens once, when the run ends, in one transaction: on a win, all pickups and the
  bonus; on a knockout, half of each Liens total (rounded down) and half of the boxes (rounded
  down); on abandoning (§7), as a knockout. Then the run row is marked finished. The end screen shows
  what was kept.
- XP for the card: the builder reuses the arena's XP helper with an amount per room cleared.

### 6. Health and knockouts

- The player keeps their health between rooms (no full heal), aura regenerates as in the arena.
  Clearing a room heals a small fixed share (builder tunes, ~15% of max).
- A knockout **ends the run** (no respawn): the end screen shows the halved loot. This differs from
  the arena, where a knockout respawns; it is a mode rule.

### 7. Run lifecycle and persistence

- **Start:** `/dungeons enter` checks the limit as today, consumes one use, creates the run row
  (seed, player, status `active`) and answers with `LaunchActivity()`. If the player already has an
  active run, it launches the Activity on that run without consuming a use.
- **Activity routing:** when the Activity opens, the page asks the server what the player has: an
  active dungeon run takes priority over the guild's arena; otherwise the arena lobby shows as today,
  with a "Dungeon (N left)" line that tells the player to use `/dungeons enter`. (The Activity
  cannot receive launch parameters from the command, so the server's state decides.)
- **Card:** the run uses the player's selected card at start, recorded on the run row; changing
  `/select` mid-run does not change it. No selected card → `/dungeons enter` asks to pick one first.
- **Websocket:** a dungeon mode on the same hub: `mode=dungeon&run=<id>`. The room is keyed by the
  run id; only the run's player may connect (party of one), a second tab replaces the first, as in
  the arena.
- **Saving progress:** the run row stores which rooms are cleared, which pickups are taken (with
  amounts) and the player's health, saved on every room clear and pickup. On a restart, the first
  reconnect rebuilds the floor from the seed and puts the player at the start of the room they were
  in, that room reset if it was not cleared.
- **Abandon:** a run with nobody connected for 30 minutes, or still active at the next limit reset,
  ends as a knockout (half loot) by a River job.
- **End:** the run row is marked `won` or `lost`, the payout is written, and the bot posts a short
  result in the channel the run was launched from (rooms cleared, loot kept). The run row is kept
  for history; the old "delete the dungeon row on end" goes.
- A migration evolves the `dungeons` table (status, guild and channel ids, progress columns,
  `ended_at`, `card_id`) rather than a new table. Old-format rows still open at migration time are
  deleted and their players get one use back.

### 8. Client

- The canvas client in `www/src/lib/arena/` becomes shared: input, prediction, net, sprites and the
  HUD are mode-agnostic; a dungeon view adds tile drawing (walls, pillars, pits, spikes,
  decoration), doors (open/locked), pickups, chests, Ambrosius and his offers, and the minimap.
- **Room transitions:** walking through a door slides the camera to the next room; the server sends
  the new room's tiles and entities in the snapshot.
- **Minimap:** top corner, rooms as small squares: the current room highlighted, cleared rooms
  filled, seen-but-unvisited rooms outlined, unseen rooms hidden. Special rooms show their icon once
  seen. The secret room shows only once found.
- **HUD:** health, aura, semblance and skill cooldowns as in the arena, plus the run's Liens and
  boxes picked so far.
- **End screen:** win or knockout, loot kept, a button closing the Activity.
- Touch controls carry over unchanged; phones stay first-class.

### 9. What goes away

- The `dungeons` submodule (the old canvas page) and `web/dungeons` (its API and page).
- `internal/maze` if nothing else uses it.
- The client-trusting `EndDungeon` endpoint.

## Milestones (each lands on preprod)

1. **Shared core:** `internal/live` split out of the arena, tile collision; the arena plays exactly
   as before (its tests pass, a preprod smoke test).
2. **Floor and rooms:** generator, templates and their validation test, dungeon mode with doors,
   Grimm behaviours, traps; a dungeon practice room (no rewards) reachable from the Activity lobby
   for playtesting.
3. **Real runs:** `/dungeons enter` launches the Activity, run rows, pickups saved, payout rules,
   knockout ends the run, abandon job, result message; old dungeon page and submodule removed.
4. **Content and polish:** treasure, Ambrosius and secret rooms, minimap polish, more templates,
   balance from playtests.

## Calls made without the owner

- Ambrosius's offers are taken by walking onto them, not with a confirm button.
- The run locks the card selected at start.
- An active run takes priority over the arena when the Activity opens.
- Halving rounds down, so a lone box is lost on a knockout.
- An abandoned run (30 min without a connection, or at the next limit reset) pays like a knockout.
- Old unfinished dungeons are deleted at migration and refunded.

## Left to the builder

Exact room size, tuning numbers (enemy stats, wind-ups, heal on clear, bonus amounts, rare-box
odds), whether pickups are rows or JSONB, and the names of new types and packages beyond those
fixed above.

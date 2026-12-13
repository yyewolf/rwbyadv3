# Grimm, arenas and mission flavours: design

Date: 2026-12-13
Status: draft for the owner's approval. The "Later" items of [docs/ROADMAP.md](../../ROADMAP.md):
Grimm/PvE and arenas (Phase 3), v2 mission flavours and Grimm hunts (Phase 4).

## Intent

v2 had Grimm cards, server arenas and flavoured missions, and v3 has none of them yet. The owner
wants Grimm to be **both** enemies and collectibles, with enemies coming first. They left the shape
of arenas to me, and I chose a Discord raid on the duel engine. So the duel engine
(`internal/duel`, `internal/duels`) gains a computer-controlled side. Grimm become cards you fight
alone or as a server, and later cards you own and send on hunts.

## Goals

1. **Grimm roster.** The 11 v2 Grimm (`RWBY-Adventuresv2/grimms/*.go`) become `type: grimm` cards
   in the cards repo, ported with the same mapping as the characters.
2. **Solo PvE.** `/grimm fight` sends your selected card against a random Grimm. You pick moves
   with the duel buttons, and the Grimm picks its own.
3. **Arenas.** Now and then a boss Grimm appears in an active server. Players join with their
   selected card, and together they wear down one shared health pool before a deadline. Loot is
   shared by contribution.
4. **Grimm as collectibles.** Grimm cards drop from Grimm boxes. You own, trade, sell, select and
   duel with them like characters.
5. **Hunts send a Grimm** (as in v2), and missions send a character.
6. **Mission flavours.** Each mission or hunt gets a v2 flavour ("Search and Rescue", "Destroy
   Beacon", ...), shown when it starts and in its own return message.

## Non-goals

- A web arena page, websockets, or the v2 click-to-hit mechanic.
- Team fights inside the engine (N fighters in one `duel.Fight`).
- Ranked PvE, leaderboards, seasonal events.
- Spawning missions from chat messages, or durations counted in messages (both v2 mechanics).
  v3 keeps command-started, timer-based expeditions.

## Anti-goals

- PvE must not become an XP or Liens printer that beats `/daily`, missions and duels. Every
  reward source is capped per day.
- An arena must never block a channel or the bot. Arenas end on a deadline, whatever players do.
- No new engine rule just for Grimm. A Grimm is a card, and its special move is a semblance.

## Approaches considered

**Grimm's role.** The options were enemies only, collectibles only (as in v2), or both. The owner
picked **both, enemies first**.

**Arenas.**
1. *A web click page, as in v2.* Fast and social, but your cards play no part, and it needs a live
   websocket page in `www`.
2. *A Discord raid on the duel engine (chosen, my pick, which the owner accepted).* Your card and
   its moves matter, and it reuses the duel code. It is slower than clicking.
3. *A true N-vs-1 fight in the engine.* It would be the most faithful raid, but it means rewriting
   an engine that is two-sided throughout (`Side`, `other(s)`, hooks), for one feature. Rejected.

**How a raid uses a 1v1 engine (my call).** Each participant plays a **personal 1v1 fight**
against their own copy of the boss. The damage the boss copies take is added up against one
shared **arena health pool**. This keeps the engine unchanged, lets every player play at their own
pace with no group turn to sync, and reuses PvE fights entirely.

## Design

### 1. Grimm cards (cards repo + importer)

- `scripts/port_grimm.py` (or a `--grimm` mode of `port_attacks.py`, builder's call) reads
  `grimms/*.go` and writes `cards/yml/<id>.yaml` with `type: grimm`, `team: Grimm` and
  `categories: [Grimm, Classic]` or `[Grimm, Rare]` from v2's `Category`. It uses the character
  mapping: base stats, `power = round(1.6 × Damages)`, cooldowns, and the special move as a YAML
  semblance (`Special.Every` → `aura_cost`, constants → power/heal/stun, stat changes → effects).
  The importer already does all of this.
- Images: v2 has Grimm art in `cdn/` (the builder must check where). Cards without art use the
  existing placeholder.
- `duelsim check` passes on the full set. `duelsim matrix` is run with Grimm included, and Grimm
  outliers go into `PORT_REPORT.md`.
- **Normal boxes must not drop Grimm** (my call). The box filters gain `filters.IsType(t)`, and
  every existing box adds `IsType(character)`.

### 2. The computer-controlled side

- Move the greedy policy from `cmd/duelsim/policy.go` into `internal/duel/ai` (or
  `duel.GreedyChoice`), shared by duelsim and the game. It is deterministic given an rng, and the
  rng is seeded from the fight seed.
- The game stores **both sides' choices**, the AI's included, so a replay never depends on the
  policy code staying the same.

### 3. Solo PvE: `/grimm fight`

- New table `pve_fights` (my call: a separate table, because `duels.opponent_id` is a non-null
  player foreign key with challenge semantics):

  | column | |
  |---|---|
  | id | uuid |
  | player_id, card_id | the player and the card they chose |
  | kind | `solo` or `arena` |
  | arena_id | nullable, set for arena fights |
  | fighters | jsonb snapshot `[player card, grimm]`, same shape as `duels.fighters` |
  | seed | bigint |
  | choices | jsonb `[[player, grimm], ...]` |
  | status | `active`, `finished` |
  | result | `win`, `loss`, `draw`, `fled`, `timeout` |
  | boss_damage | int: damage the Grimm took, which arenas add up |
  | channel_id, message_id, turn_deadline | as in duels |

- Flow: `/grimm fight` picks a random Grimm. Its level is the card's level ±2 and its rarity is
  rolled like a box (my call). The command posts the same fight embed as `/duel`, with a "Choose
  move" button. Clicking a move resolves the turn **immediately**, because the Grimm picks at the
  same moment. Turns time out after 2 minutes. On a timeout the default move is played, and two
  misses mean you flee (a loss, no rewards). `/grimm flee` ends the fight.
- One active PvE fight per player, separate from duels.
- Rewards on a win: card XP like a duel win, and Liens `30 + 5 × Grimm level`. A loss gives
  nothing. Capped at **10 rewarded Grimm fights per day** (a new `player_limits` counter, reset
  by the existing daily cleanup).
- Code reuse: the builder extracts what `internal/duels` shares (fight cache keyed by id, replay
  from fighters + seed + choices, render helpers, turn-timeout worker). A new `internal/pve`
  package then uses it. Duels behaviour must not change, and their tests still pass.

### 4. Arenas

- New table `arenas`: id, guild_id, channel_id, message_id, boss card type, boss level, max_health,
  damage_dealt, status (`active`, `won`, `lost`), ends_at.
- **Spawn (my call, after v2):**
  - On guild message activity (the existing message-XP handler), an arena spawns with a 2 %
    chance per message.
  - Only when the guild's `ArenasEnabled` setting is on (a new `GuildSetting` column, default on,
    toggled with `/config toggle`), and no arena has run in that guild in the last 5 hours.
  - It posts in the guild's notification channel if one is set, otherwise in the channel of the
    triggering message.
  - Preprod also gets `/preprod arena` to spawn one on demand.
- **Boss:** a Grimm of the Rare category (Nuckelavee, Queen Lancer, ...) at level 20. The pool is
  `max_health = 1500 + 400 × expected players`, with expected players fixed at 5 at first (my
  call, tuned with duelsim later).
- **Join:** the arena message has a **Join** button and a live pool bar. Joining starts a `kind =
  arena` PvE fight for that player against the boss card, at the arena's boss level. You can join
  once per arena, and you need a selected card.
- **Pool:** every resolved turn of an arena fight adds the boss's damage taken that turn to
  `arenas.damage_dealt`, with a row lock. When the pool reaches `max_health`:
  - the arena is `won`;
  - every still-running arena fight ends as `win`;
  - the arena message is edited.

  A personal fight lost to the boss just ends that player's participation.
- **Deadline:** 15 minutes, run as a River job. If the pool isn't empty by then, the arena is
  `lost` and the open arena fights end (`timeout`).
- **Message updates:** the pool bar is redrawn at most every 5 seconds (a debounced edit), so
  many players don't hit Discord's rate limits.
- **Loot on a win**, per participant, scaled by share of damage (my call):
  - Liens `100 + share × 1000`;
  - card XP like a duel win;
  - the top contributor gets a Grimm box (when §5 exists, otherwise a classic box).

  Participants who dealt under 2 % of the pool get nothing. Arena loot isn't counted against the
  daily PvE cap. Arenas are already rare.

### 5. Grimm as collectibles

- **Grimm boxes.** New `LootBoxType` values `classic_grimm` and `rare_grimm`, filtered by
  `IsType(grimm)` plus the category. They appear in `/shop` (Liens / gold stars, prices left to
  the builder in line with the existing box prices), and as the arena top-contributor reward.
- **Starter Grimm.** Otherwise no existing player could go on a hunt. Every player gets **one free
  classic Grimm box**: a data migration for existing players, and in `/begin` for new ones (my
  call).
- **Grimm are ordinary cards:** inventory (`type` filter: `characters`, `grimm`), market,
  trades, `/select`, duels. `/inventory` and `/info` label them as Grimm.
- **Hunts take a Grimm.** `/hunt start` refuses a character card ("Hunts are for Grimm, send a
  character on `/mission`"), and `/mission start` refuses a Grimm.

### 6. Mission flavours

- `Expedition` gains `flavor` (string), picked at random at start from the kind's list:
  - missions: `search_rescue`, `search_destroy`, `perimeter_defense`, `village_security`,
    `bounty`, `escort`;
  - hunts: `find_baby`, `destroy_town`, `kill_hero`, `salem_task`, `restore_sleep`,
    `destroy_beacon`.
- The start message names the flavour ("Your card left on a **Search and Rescue** mission ...").
  `/mission status` shows it, and the return DM uses that flavour's v2 win text
  (`missionWinMessages` / the hunt equivalent in `RWBY-Adventuresv2/main/commands/missions`),
  rewritten for v3's rewards. Rewards don't depend on the flavour.
- Older rows with an empty flavour render as today.

## Order of work

1. Grimm cards: importer, cards repo, `filters.IsType`, normal boxes exclude Grimm.
2. Shared AI policy, then extract shared fight code from `internal/duels`.
3. `pve_fights` and `/grimm fight` / `/grimm flee`, rewards, timeouts.
4. Arenas: table, spawn, join, pool, deadline, loot, `/config toggle arenas`, `/preprod arena`.
5. Mission flavours. These are independent and can run in parallel with 2 to 4.
6. Grimm collectibles: Grimm boxes, the starter box, `/select` and inventory filters, hunts take
   Grimm.
7. Docs: player guide (`docs/index.md`), roadmap.

## Testing

- Importer: the Grimm mapping (Python unit tests next to the script). `duelsim check` on the full
  set.
- AI policy: deterministic for a seed, and always a legal choice.
- PvE: state transitions as pure functions with table tests, a replay test (rebuild from the row
  after N turns, compare snapshots), and the reward cap.
- Arenas: pool accounting with concurrent turns (DB test with `TEST_DATABASE_URL`), win ends the
  other fights, deadline loses, loot shares sum correctly, spawn cooldown and toggle.
- Boxes: normal boxes never yield Grimm, and Grimm boxes only yield Grimm.
- Duels: the existing tests stay green after the extraction.

## Left to the builder

Package names and the exact extraction boundary in `internal/duels`, Grimm box prices, embed
wording, where v2 Grimm art lives, and the duelsim numbers (arena health, Liens) after a first
matrix run.

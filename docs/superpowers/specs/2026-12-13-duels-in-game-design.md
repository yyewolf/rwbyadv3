# Duels in the game: design

Date: 2026-12-13
Status: written autonomously while working through the roadmap; the owner can revise any decision
below. Phase 3 of [docs/ROADMAP.md](../../ROADMAP.md).

## Intent

The duel engine (`internal/duel`, see `2026-12-12-duel-engine-design.md`) runs fights in tests and
in `cmd/duelsim` only. This phase puts it in front of players: a `/duel` command, fights played
with Discord buttons, fights that survive a bot restart, rewards, and the full v2 roster ported to
the new card format.

## Goals

1. **Roster:** every v2 character playable, with attacks, Aura and a semblance.
2. **`/duel`:** challenge another player, fight with your selected card, see each turn rendered.
3. **Persistence:** a fight is stored as its inputs (fighters, seed, choices). Resuming means
   replaying, so no engine state is ever serialised.
4. **Timeouts:** a player who stops answering can't block the other forever.
5. **Rewards:** XP for both cards, liens and player XP for the winner, capped per day.

## Non-goals

Grimm/PvE, arenas, ranked ladders or ELO, team fights, spectator betting, duels against yourself
or bots.

## 1. Roster

### Engine: YAML-only semblances

The engine design required a script for every semblance. Most v2 semblances only set a fixed
damage, heal or stun value, and 180 one-line scripts would be ceremony, which the engine design
names as an anti-goal. So `cards.Semblance` gains the same optional fields as an attack:
`power`, `heal`, `stun` and `effects`. Resolution rules:

- If the card's script defines `semblance(ctx)`, the script runs (as today) and the new fields
  must be absent (load error otherwise, so one source of truth).
- Otherwise the semblance resolves exactly like an attack with those fields, with id `semblance`
  in events. A semblance with no script and none of the fields is a load error.
- `aura_cost` stays required for semblances.

### Import

`scripts/import_characters.py` on `feat/import-characters` (and the matching branch of the cards
repo) produced 201 YAML files with base stats only. Extend it to also emit, from
`RWBY-Adventuresv2/characters/*.go`:

| v2 | v3 |
|---|---|
| `Damages` (already a % of the damage stat in v2) | `power` = round(1.6 × Damages), clamped 20..150 (v2 also added `damage − armor` to every hit, so its raw percentages ran low; 1.6 brings them to the hand-made cards' range) |
| `Speed` | `speed` |
| `StunChance` | `stun` |
| `Heal` (already a % of the healing stat in v2) | `heal` = Heal |
| `Every` (cooldown) | `cooldown` = Every − 1 when Every ≥ 3, else none |
| `DodgeChance` | dropped (dodge comes from speed) |
| semblance `d.Damage`/`d.Heal`/`d.StunChance` constants | YAML semblance `power` (same 1.6 scaling) / `heal` / `stun` |
| semblance `Every` | `aura_cost` = 15 × Every, clamped 20..60 |
| `Desc` | semblance `desc` |

- `aura` base stat: `round(0.5 × health)` until balance says otherwise.
- The ~17 semblances whose `Main` does more than return constants: emit the closest constant
  version plus a `# TODO(script)` comment naming the v2 behaviour, and list them in the import
  report. Hand-written scripts for them are a follow-up, done by the owner or later.
- Wiki-only characters with zeroed stats are not emitted (they'd fail validation). The importer
  prints them.
- Existing hand-written cards (`ruby`, `nora`, `adam`) win over imported ones with the same id.
- Rarity: v2 `Rarity` is a per-character drop weight; keep it as a new optional `weight` field
  (default 1) only if the lootbox filters can use it cheaply, otherwise drop it.

After import, `duelsim check` must pass on the full set, and `duelsim matrix --policy greedy` is
run once; outliers (win rate > 80 % or < 20 % across the matrix) are listed in the cards repo
README for the owner to balance, not auto-tuned.

## 2. `/duel`

Subcommands (Menu "Duels"):

- `/duel challenge @player`: both players need a selected card (`/select`). The challenger's
  card is fixed when challenging, the opponent's when accepting. Posts a public message with
  Accept and Decline buttons, usable only by the challenged player. Expires after 5 minutes.
- `/duel forfeit`: forfeits your active duel.
- `/duel status`: re-posts your active duel's message (useful when it scrolled away).

Constraints: one pending or active duel per player, no self-challenge, no bots, the cards stay
usable elsewhere (duels don't lock cards: the fighter's stats are snapshotted at start).

### Fight message

One public message per duel, edited each turn:

- Embed: both fighters (name, level, rarity), Health and Aura bars, active statuses, turn number,
  and the last turn's events rendered as short lines.
- Components: a single **Choose move** button. Pressing it gives the pressing player (if they are
  a fighter in this duel) an ephemeral message with one button per legal choice
  (`fight.Choices`), the semblance labelled with its Aura cost. Picking locks the choice
  ("Locked in: Petal Dash. Waiting for your opponent."). This keeps each player's legal moves
  private and avoids a shared row of buttons that only half applies to the clicker.
- When both choices are in, the turn resolves, the public message is edited with the new events,
  and the choices are appended to the stored list.
- A finished duel shows the winner, the reason and the rewards, with no buttons.

Event rendering is a pure function `render(events, names) []string` in the duel command package,
unit-tested with the engine's events.

## 3. Persistence and resume

New table `duels`:

| column | |
|---|---|
| id | uuid |
| challenger_id, opponent_id | players |
| challenger_card_id, opponent_card_id | nullable until accepted |
| fighters | jsonb: per side `{card_type, level, iv, rarity, buffs}` snapshot taken at accept time |
| seed | bigint |
| choices | jsonb: `[[a, b], ...]` resolved turns |
| pending_a, pending_b | jsonb nullable: choice made this turn |
| missed_a, missed_b | consecutive timeouts |
| status | `pending`, `active`, `finished`, `declined`, `expired` |
| winner_id | nullable; null + finished = draw |
| end_reason | knockout, turn_cap, forfeit, timeout, script_error |
| channel_id, message_id | the public message |
| turn_deadline | timestamp |

- An in-memory cache maps duel id → `*duel.Fight`. On a miss (restart, eviction), the fight is
  rebuilt from `fighters` + `seed` through the card library and the stored `choices` are
  replayed. Same seed and choices give identical state, which the engine already guarantees and
  tests.
- If a card in the snapshot no longer exists (removed from the cards repo), the duel ends as a
  draw with reason `script_error` and no rewards.
- Choice writes use a row lock (`SELECT … FOR UPDATE`) so two simultaneous clicks can't both
  resolve the turn.

### Timeouts (River jobs, so they survive restarts)

- Challenge: a job at +5 min marks a still-pending duel `expired` and edits the message.
- Turn: each turn schedules a job at `turn_deadline` (2 minutes), unique per duel and turn. If a
  side hasn't chosen, it gets its first legal choice and its `missed` counter increases; a choice
  made in time resets it. Two consecutive misses forfeit. If neither side chose, both get the
  default and both counters increase.

## 4. Rewards

On a finished duel that wasn't a draw or a script error:

- Winner card: card XP like a dungeon win; loser card: half of it.
- Winner player: player XP via `GetXPReward(difficulty=1, false)` and `50 + 10 × winner level`
  liens.
- Rewards are granted at most **10 times per player per day** (counter in `player_limits`, reset
  with the existing daily cleanup). Beyond that the duel is still played and recorded, without
  rewards, and the result says so. This limits alt-account farming without blocking play.
- Level-ups go through the existing level-up notifications.

## Testing

- Card parsing: YAML semblance fields, script/YAML exclusivity, the importer's mapping (Python
  unit tests next to the script).
- Engine: a YAML-only semblance resolves like an attack.
- Duel command logic kept out of Discord handlers where possible: state transitions
  (pending → active → finished, timeouts, missed counters, reward cap) as pure functions with
  table tests, and a replay test: build a fight, play N turns, rebuild from the stored row,
  compare snapshots.
- With `TEST_DATABASE_URL`, the repository functions (create, lock and append choice, finish).

## Order of work

1. Engine: YAML-only semblances (this repo).
2. Importer + cards repo branch: full roster, `duelsim check` green, matrix report.
3. Model + migration + repository for `duels`.
4. `/duel` command, rendering, timeouts.
5. Rewards.

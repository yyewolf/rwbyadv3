# Duel Activity: design

Date: 2026-12-14
Status: implemented on feat/duel-activity. Builds on the duel engine
(`2026-12-12-duel-engine-design.md`), duels in the game (`2026-12-13-duels-in-game-design.md`) and
the Activity hub (`2026-12-13-arena-activity-design.md`, `2026-12-13-dungeon-activity-design.md`).
Branch `feat/duel-activity`, on top of `test/rulebook`.

## Intent

Duels work but are not fun. A fight is about ten turns of picking an attack from an ephemeral
Discord message, then reading a block of text; a turn may wait 2 minutes, and the obvious pick is
nearly always "the strongest attack off cooldown", so there is no reason to think about what the
other player will do.

The owner wants duels **in the Activity, turn-based, on a proper game screen built with the new
design kit, and fun**. Fun means four things, matchmaking excluded:

1. **The reveal is a payoff:** both picks flip together and the turn plays out beat by beat.
2. **Real decisions:** reading the opponent matters, through a clash triangle between attack types.
3. **Shorter fights:** 30-second turns instead of 2 minutes.
4. **Worth watching:** anyone can open the Activity and spectate a duel live.

## Goals

1. **Clash:** every attack has a clash type; types form a matchup table held in the rules. When both
   picks have types and one beats the other, the winner acts first and deals +20 % damage on that
   action. The table is data, so new types are a table row plus card tags.
2. **Ready for more mechanics:** the turn resolution is split into named phases and fighters carry a
   named-resource slot, so a later combo meter or second action is an added phase and resource,
   not a rewrite. No resource is added now.
3. **Duel room in the live hub:** `mode=duel` over the Activity's existing WebSocket. Fighters pick
   through it; everyone connected (fighters and spectators) receives each resolved turn.
4. **Duel screen** in the Activity, composed from `@rwby/design-core`.
5. **Discord side reduced to the edges:** challenge (Accept/Decline), then one message with a
   **Join duel** button that launches the Activity, kept up to date with a compact score, and the
   result. The Discord move picker is removed.
6. **Every new rule pinned** in the rulebook goldens (`task rules`).

## Non-goals

Matchmaking or ranked play, new resources (combo meter, two actions per turn) — prepared for, not
built —, betting, bots as opponents, team duels, changes to rewards.

## Anti-goals

- **Guessing contests.** Winning a clash must reward a good read without making card strength
  irrelevant. A weak card reading perfectly should still lose to a much stronger one most of the
  time. "Not overpowered either" (owner).
- **Two fight UIs.** The button fight is removed, not kept as a fallback.
- **Game state in the hub.** The duel row stays the single source of truth; the room is a relay.

## Constraints

- The bot runs as **one replica** (the `internal/events` bus is in-process). The room can rely on
  in-process notification for turns resolved elsewhere (the River turn-timeout job).
- A duel is stored as its inputs (fighters, seed, choices) and replayed to resume. Clash must be a
  pure function of the two choices and the fighters, so replays stay exact. Existing finished duels
  replay through the cache only while active; changing the rules mid-duel on deploy is accepted
  (active duels at deploy time are rare and short).
- Discord Activities open outside voice channels and do not move the user (owner), so "Join duel"
  works from any text channel.
- Randomness stays seeded (the rulebook depends on it).

## Approaches

Considered for the transport (owner picked **A**):

- **A. Duel room in the live hub (chosen).** The Activity already logs in and opens a socket to the
  hub for arenas and dungeons; a duel is one more room type. Spectators are just more connections,
  so the watching count is free. The 20 Hz tick is not needed; the room is event-driven.
- **B. HTTP pick endpoint + SSE stream per duel.** Simpler in isolation, but a second real-time path
  with its own auth and Discord URL-mapping rules, and spectator presence built by hand.

Considered for depth (owner picked **B now, structured for C**):

- A. Presentation only, rules untouched — decisions stay shallow.
- **B. Clash triangle derived from the existing melee/ranged/dash tags (chosen).**
- C. B plus new resources (combo meter, two actions) — later; the engine is prepared for it.

Considered for the clash reward (owner picked **1**): (1) act first + damage bonus; (2) hard counter,
the loser's hit misses — too swingy; (3) act first + stun the loser — overlaps the stun mechanic.

## 1. Engine: clash

### Types and the matchup table

- `duel.Rules` gains `Clash ClashRules`:
  - `Beats map[string][]string` — default `{"dash": ["ranged"], "ranged": ["melee"], "melee": ["dash"]}`.
  - `BonusPct int` — default **20**: the winner's action this turn deals `power × (100 + BonusPct) / 100`.
    Applied to the action's YAML power (attack or YAML semblance) before the existing damage pipeline;
    a scripted damage call made during that action gets the same multiplier.
  - `FirstStrike bool` — default true: the clash winner acts first regardless of priority.
- An attack's clash type: the YAML field **`clash:`** on the attack (new; `type` is taken by the card
  type). Values: any key of `Beats`, or `none`. When absent: **`none` if the attack has `power: 0`**
  (guards, heals, buffs), otherwise `cards.AttackKind(attack)` (the arena's melee/ranged/dash tag).
  The load-time check rejects a `clash:` value that is not `none` and not in the table.
- Semblances have no clash type (always neutral): semblance timing stays its own decision.

### Resolution

`Fight.Resolve` is split into phases, in this order, each its own method so later mechanics slot in:

1. `turnStart` — script `on_turn_start`, aura regen, burn ticks (unchanged behaviour).
2. `clash` — computes the outcome from the two choices: `none` (either side neutral, same type, or no
   matchup), or `winner side`. Emits **`EventClash`** `{Actor: winner, Attack: winner's id, Target
   attack: loser's id}` — or nothing when there is no clash.
3. `order` — the clash winner first when `FirstStrike`; otherwise the existing priority + seeded tie.
4. `actions` — unchanged, with the bonus applied to the winner's action.
5. `turnEnd` — status ticks, turn cap (unchanged).

A stunned clash winner still loses its action (stun wins over clash); the clash event is still
emitted so the screen can show it. Dodge still applies to the boosted hit.

### Resources (prepared, not used)

`fighterState` gains `resources map[string]int`, empty, readable from scripts as
`ctx.resource(name)` and writable through `ctx.add_resource(name, n)`, and visible in `FighterView`
as `Resources map[string]int`. Nothing sets them yet. This is the seam for C. (Builder's call
whether the script functions land now or with the first resource; the state field and view land now.)

### Scripts

New optional hook `on_clash(ctx, won)` on the card script, called for both sides after the clash
event when a clash happened. No existing script needs it; it exists so card identity can play with
clashes later. Covered by one test script.

### Balance check

Before the bonus is frozen: run `duelsim matrix` over every card pair with and without clash
(`BonusPct 0` / `20`), with a **clash-aware policy** added to `cmd/duelsim` (picks the attack that
beats the opponent's most likely pick from their last two turns, else greedy). Acceptance: no
matchup's win rate moves by more than **15 points**, and the median move is under **8 points**. If
it fails, lower `BonusPct` (floor 10) before considering other levers. The matrix summary goes into
the PR description and the clash numbers into the `duel` rulebook.

## 2. Duels: timing and flow

- `TurnTimeout` becomes **30 s**. The **first turn gets 2 min** (`FirstTurnTimeout`) so both fighters
  have time to open the Activity after Accept. Missing two turns in a row still forfeits.
- Accept, Decline, Forfeit, expiry, rewards and the persistence model are unchanged.
- After every resolved turn, finish or forfeit, the engine publishes **`events.DuelUpdated`** with
  the duel id on the in-process bus (new key). The existing `Renderer` still updates the Discord
  message.
- `PickOutcome` and `Pick` stay as they are; the hub calls `Engine.Pick` exactly like the button did.

## 3. Hub: the duel room

- `serveWS` gains **`mode=duel`**, optional `duel=<id>`.
  - Without `duel`: the session player's open duel (`Engine.OpenDuel`). None closes **4013
    `no_duel`**.
  - With `duel`: that duel; the player is a fighter if their id is on the row, else a spectator.
    Unknown id closes 4013.
- One room per duel id (`duel:<uuid>`). The room keeps no fight state: on join and on every
  `DuelUpdated` it loads the row, gets the fight from the engine's cache, and sends.
  It does not tick; its loop waits on client messages, bus updates and the idle timer.
- **Messages, server → client** (short keys like the other modes):
  - `welcome` `{t, v:1, mode:"duel", id, side: 0|1|-1, duel}`; `side -1` is a spectator.
  - `state` `{t:"duel", turn, deadline (unix ms), status, fighters:[2]{name, card, rarity, level,
    hp, mhp, aura, maxa, statuses, resources}, locked:[2]bool, choices (own side only, with id, name,
    clash type, power, cooldown left, aura cost, legal), watching}` — never reveals the opponent's
    pending pick, only that it is locked.
  - `turn` `{t:"turn", n, events:[...]}` — the resolved turn's engine events (including
    `clash`), in order, for the client to animate; sent before the new `state`.
  - `end` `{t:"end", winner side|-1, reason, notes (rewards lines), recap}` then the room closes
    **4014 `duel_over`** after the end screen (reuse `EndScreen`).
- **Client → server:** `{t:"pick", c:"<attack id>|semblance"}` from fighters only; the server
  answers `{t:"err", m}` with the friendly text on refusal. Spectators' picks are ignored.
- Reconnect = join again; the state message is complete, so refresh mid-turn works.
- **Recap** for the end screen, computed from the replayed events: clashes won per side, damage dealt
  per side, biggest hit, turns. (Builder picks the "turning point" heuristic or drops it.)

## 4. Discord

- Accept turns the challenge message into the **duel message**: both fighters, a compact HP line per
  fighter, the turn number, and a **Join duel** button (any user may press it; it launches the
  Activity via `event.LaunchActivity()`, as `/dungeons enter` does). Updated after each turn by the
  existing renderer, without the per-turn event log.
- Finished: the message shows the winner, the rewards lines and the recap line; the button goes.
- `/duel status` re-posts that message. The `Choose`/`Pick` components and `ChoiceRow` are removed.

## 5. Activity screen

- The Activity's landing view checks, in order: the player's open active duel → duel view as a
  fighter; else active duels whose row's channel is the Activity's channel → list them, tap to
  spectate; else the existing lobby (arena, dungeon). Exposed through the existing
  `/apis/arena/state` (adds `duel` and `channelDuels`).
- New `www/src/lib/duel/Duel.svelte`, composed from `@rwby/design-core`: two `GameCard`s facing each
  other, `ProgressBar` HP and Aura, `StatBlock`/status chips, `Button`s for moves, `Panel` for the
  log, Chakra Petch HUD, canvas-purple `.ra-backdrop`. First page in `www` to use the kit's
  components (the tokens are already imported).

```
┌──────────────────────────────────────────────────────┐
│  Turn 4                          ⏱ 0:24   👁 3 watching│
│   ┌──────────┐                       ┌──────────┐    │
│   │  RUBY    │     CLASH!            │  WEISS   │    │
│   │  (art)   │   Petal Dash ▶        │  (art)   │    │
│   │ ★ Lv 42  │   beats Glyph Shot    │ ★ Lv 39  │    │
│   └──────────┘                       └──────────┘    │
│   HP ██████████░░ 182               HP ███████░░░ 121 │
│   Aura ████░░░░░░ 40              Aura ██████░░░░ 61  │
│   🔥 burn 2                         🛡 guard 1        │
│  ─ Petal Dash hits for 62 (+20% clash) · Weiss dodges ─ │
│  [⚔ Scythe Sweep] [➶ Sniper Shot] [» Petal Dash cd2]  │
│  [🛡 Take Cover]  [✦ Semblance · 30 Aura]            │
└──────────────────────────────────────────────────────┘
```

- **Picking:** move buttons show the clash icon (⚔ melee, ➶ ranged, » dash, none for neutral),
  power, cooldown and Aura cost; illegal ones are disabled with the reason. Picking locks the
  buttons and shows "Locked in — waiting"; the opponent's card shows a face-down "locked" marker.
  A visible countdown to the deadline; the clash triangle is shown as a small legend.
- **Reveal:** on `turn`, both picks flip together, the clash banner shows if any, then each event
  plays in order (~400–600 ms per beat: lunge, damage number, dodge, stun, status, heal), bars
  animate, then the next `state` unlocks picking. Reduced motion: no lunges, numbers and bars only.
- **Spectators** see the same screen without move buttons.
- **End screen:** winner flare (`CardReveal`-style spring on the winner's card), rewards lines,
  recap.
- Mobile-first layout: the Activity runs on phones too; cards stack vertically under ~480 px.

## 6. Tests and rules

- Engine: clash outcome table (every type pair incl. `none`), first strike, bonus applied once to
  the right action, stunned winner, dodged boosted hit, `on_clash` hook, `clash:` load validation,
  default type derivation (`power: 0` → none).
- Rulebook: the `duel` rulebook adds the clash table, bonus and derived clash type of every attack
  in the library (in the library listing); every-card-vs-dummy and replays goldens change and the
  diff is reviewed, not just regenerated. The `duels` rulebook adds the new timeouts.
- Hub: duel room join as fighter / spectator / no duel, pick relayed, opponent pick never leaked
  in `state`, update fan-out on `DuelUpdated`, end and close code. Store calls behind the existing
  `Store` interface so these run without a database.
- Client: `npm run check` clean; a Playwright screenshot of the duel screen in dev mode (fighter
  and spectator) for the owner.

## Left to the builder

Exact animation timings and visuals within the kit, the recap's turning-point heuristic, whether
the resource script functions land now, internal method names, message field names beyond those
listed, how the clash-aware policy guesses.

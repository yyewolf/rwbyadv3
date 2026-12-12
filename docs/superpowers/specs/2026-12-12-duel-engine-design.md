# Duel engine and card scripting: design

Date: 2026-12-12
Status: draft, awaiting approval (revised 2026-12-13: stats computed when needed)

## Intent

v2 had turn-based player-vs-player duels (`RWBY-Adventuresv2/main/commands/duels`). v3 has none:
cards in `cards/` (the `rwbyadv3-data` submodule) carry only base stats. The owner wants to bring
duels back, but not all at once. This step is the **foundation**: a combat engine plus a card
format that can describe attacks and semblances, so combat can be designed, written and balanced
in the cards repo before any `/duel` command exists.

v2's combat was basic, so this is also the moment to improve it. The card format is the expensive
thing to change, so it should be designed once, with the new mechanics in mind.

The only person writing cards and scripts is the owner. The scripting can be powerful; it only
has to be protected against mistakes, not against hostile authors.

### What success looks like

The owner writes a card with an unusual semblance in the cards repo, runs the simulator from a
terminal, and gets win rates and a readable fight log back. Any mistake in the card is reported
when the cards load, not halfway through a fight.

## Goals

- An engine package with no Discord, database or network code that runs a 1v1 fight to the end
  from two fighters, a seed, and each turn's choices.
- A card format: stats and attacks as plain YAML, unusual behaviour as Starlark scripts.
- Improved mechanics (see "Combat rules").
- Fights that can be replayed exactly from a seed and the list of choices.
- Load-time validation and a smoke-test fight for every card, so broken cards stop the bot at boot.
- A terminal simulator (`cmd/duelsim`) for balancing.
- A few sample cards exercising each feature, including a port of Adam Taurus's semblance
  (it stores damage taken and releases it later), which tests per-fight state.

## Non-goals (for this step)

- The `/duel` command, Discord buttons and embeds, challenges, matchmaking.
- Rewards, XP, persisting fights in the database, resuming fights after a restart.
- Team fights. Duels stay 1v1. Don't design the engine to make teams impossible, but don't build
  for them either.
- Porting v2's ~200 characters. Only the sample cards are in scope.
- Grimm or PvE fights.

## Anti-goals (failure even if it works)

- **Scripts that break replay**, for example by reading the clock or using their own randomness.
- **Every card reimplementing the rules.** If scripts compute damage themselves, rule changes
  stop applying everywhere. The engine owns the rules; scripts make requests.
- **Ceremony for simple cards.** An ordinary attack must be pure YAML, with no script.
- **Bugs that fail silently**, like v2's Adam Taurus semblance, which writes `taken` but reads
  `resetIn`, so the damage it's supposed to store never builds up.

## Constraints

- Go 1.27 module `github.com/yyewolf/rwbyadv3`. Cards load at runtime from
  `appConfig.App.CardsLocation` (`cards/yml`) through `internal/cards.ParseCards`, which exits the
  process on any error. Scripts load the same way, from the cards repo, not embedded.
- Owned cards' stats come from `models.Card.GenerateStats()`, which combines base stats, level,
  individual value (IV), rarity and buffs. Today the result is stored once in `card_stats` when a
  card drops (`internal/commands/boxes/open/open.go:149`), and level-ups never refresh it:
  `GiveXP` (`internal/models/card.go:144`) throws away the result. The engine takes **computed
  stats** as input and knows nothing about levels or IVs.
- The owner has been cutting dependencies recently. `go.starlark.net` is the one new dependency
  this design adds, and it was chosen on purpose.
- Variants merge into their parent through `doVariants`, which replaces any field the variant sets
  in full. That's already wrong for `base_stats` (a variant setting only `damage` would set
  health, armor and the rest to 0) and wouldn't work for attack lists. It has to change (see
  "Card format").

## Approaches considered

| | Approach | Trade-off |
|---|---|---|
| **A, chosen** | **Starlark**, a Python-like language embedded in Go | Built-in step limit; scripts can't reach the clock, files or randomness unless the engine provides them, so replay is guaranteed. Mistakes are caught when cards load, not in the editor. |
| B | TypeScript run by an embedded JavaScript engine | Autocomplete and type checking in the editor, but needs a build step in the cards repo and a heavier runtime. |
| C | Lua | The classic choice for game scripting, but no real step limit (only cancellation by timeout), and more ways to accidentally break replay. |
| dropped | Semblances written in Go in the cards repo | Turns the data repo into a code module and loses reloading cards without rebuilding. |
| dropped | A language of our own | The most work for the least return. |

The owner picked A.

## Decided with the owner

- 1v1 only for now.
- Starlark for scripting, and only the owner writes scripts.
- Stats and attacks are YAML. Scripts are optional and only used for unusual behaviour.
- The engine owns turn order, damage maths and randomness. Scripts read the fight and request
  effects.
- Each script runs under a step limit. Per-fight state is declared, and reads or writes of
  undeclared state are errors.
- **Stats are computed when needed, not stored.** A single pure function (for example
  `cards.ComputeStats(def, level, iv, rarity, buffs)`, including Aura) replaces reads of
  `card_stats`. The duel engine, the simulator and the inventory display all use it, so balance
  changes in the cards repo apply to every owned card straight away, and the level-up bug goes
  away. In this step `card_stats` stays as it is (still written when a card drops, no longer read
  for display). Removing the table and its insert is a later cleanup. Aura gets no database column.
- Improve v2's mechanics. The owner accepted these directions: attacks with distinct roles, Aura
  as a resource, shared status effects, and a fixed damage formula. Exact numbers come from the
  simulator.

## Combat rules

These are the rules' shape. The constants are for the builder to choose and then tune with the
simulator. Keep them in a single `Rules` struct so the simulator can change them.

**Turn flow.** As in v2, both players choose at the same time: an attack, or the semblance. The
choices are then resolved in order, highest priority first, where priority is the attack's
`speed` plus the fighter's speed stat. Ties are broken by the seeded random generator. A fighter
knocked out before their action resolves doesn't act.

**Aura** (new stat `aura` in `base_stats`, with a maximum and a current value):
- Incoming damage hits Aura first, and Health only once Aura is gone.
- Attacks can cost Aura (`aura_cost`) or restore it (`aura_gain`). The semblance always costs Aura.
- Aura regenerates by a small amount each turn.
- The trade-off: Aura you spend is shield you no longer have. That replaces v2's flat semblance
  cooldowns.
- The engine needs to know a card's maximum Aura, so the stats function computes it. Owned cards
  get Aura through the same level and IV scaling as the other stats (scaling constants are the
  builder's call).

**Damage:** `raw = attack.power% × attacker.damage`, then multiplied by
`100 / (100 + defender.armor)`, then by any status modifiers. This replaces v2's
`armor - attacker.damage` subtraction, which made armor meaningless against strong attackers.

**Dodge** depends on the speed difference between the two fighters, with a small base chance and a
cap. It replaces v2's flat `DodgeChance`.

**Stun:** the stunned fighter loses their next action. A fighter can't be stunned two turns in a
row.

**Cooldowns:** attacks may have an optional `cooldown` in turns. Aura is the main limit, so most
attacks won't need one.

**Status effects.** Scripts apply these through the engine; they don't invent their own.

| Status | Effect |
|---|---|
| `burn` | damage at the start of each turn, ignores armor |
| `bleed` | damage when the fighter acts |
| `guard` | % reduction of incoming damage |
| `buff` / `debuff` | % change to one stat (`damage`, `armor`, `speed`, `healing`) |
| `stun` | the stun above, as a status |

Each status has a duration in turns and a strength. Reapplying a status the fighter already has
refreshes its duration and keeps the stronger strength (the builder may revise this).

**End of fight:** a fighter at 0 Health loses. There's a turn cap (roughly 50, builder's choice),
after which the fighter with the higher share of remaining Health wins.

## Card format

```yaml
id: adam
name: Adam Taurus
type: character
team: White Fang
categories: [White Fang]
base_stats:
  health: 170
  aura: 80
  armor: 20
  damage: 55
  healing: 0
  speed: 7
attacks:
  - id: slash
    name: Wilt
    power: 80            # % of damage stat
    speed: 10
  - id: draw
    name: Quick Draw
    power: 55
    speed: 25
    stun: 20             # % chance
  - id: guard
    name: Sheathe
    power: 0
    speed: 30
    aura_gain: 15
    effects:             # statuses applied without a script
      - { status: guard, target: self, strength: 40, turns: 1 }
  - id: rend
    name: Rend
    power: 70
    aura_cost: 20
    script: rend_attack  # optional hook function in the card's script
semblance:
  name: Moonslice
  desc: Releases part of the damage taken since the last use.
  aura_cost: 40
script: adam.star        # path relative to the card file
state:
  taken: 0               # declared per-fight state, with its type taken from the default value
```

- Attacks can also have `heal` (% of the healing stat, as in v2). The semblance has an optional
  `speed` (default 0) used for turn order like an attack's.
- Exactly four attacks per card, as in v2 (because Discord buttons). The builder may relax this if
  the engine has no reason for it.
- Attacks and `aura` are required, so the existing cards (`ruby`, `nora`, `ruby/summer`) get
  attacks as part of this work, in the cards repo (a separate commit there, then a submodule bump
  here).
- `effects` covers ordinary statuses with no script.
- **Variant merging becomes a deep merge:** `base_stats` field by field, `attacks` by `id`
  (a variant can override a single attack's fields), `semblance` field by field, and `script` and
  `state` replaced as a whole.

## Scripting API (Starlark)

A card's script defines top-level functions. Every function is optional:

```python
def on_turn_start(ctx): ...
def on_damaged(ctx, hit): ...       # after taking damage; hit.amount, hit.source, hit.attack
def on_hit(ctx, hit): ...           # after this fighter deals damage
def before_hit(ctx, hit): ...       # may change hit.amount (multiply, add) before it's applied
def on_death(ctx): ...
def semblance(ctx): ...             # required if the card has a semblance
def <attack script name>(ctx): ...  # for attacks with `script:`
```

Adam's semblance:

```python
def on_damaged(ctx, hit):
    ctx.state.taken += hit.amount * 6 // 10

def semblance(ctx):
    ctx.damage(ctx.foe, ctx.state.taken, pierce_aura=True)
    ctx.state.taken = 0
```

The `ctx` object:
- **Read-only views:** `ctx.self` and `ctx.foe` (Health and Aura, current and maximum, stats with
  statuses applied, active statuses), `ctx.turn`.
- **State:** `ctx.state.<name>`, declared in YAML. Reading or writing an undeclared name, or
  assigning the wrong type, is a script error.
- **Randomness:** only through `ctx.roll(percent) -> bool` and `ctx.randint(lo, hi)`, which use
  the engine's seeded generator.
- **Effects:** `ctx.damage(target, amount, ...)`, `ctx.heal(target, amount)`,
  `ctx.apply(target, status, strength, turns)`, `ctx.cleanse(target, status)`,
  `ctx.aura(target, delta)`, `ctx.log(text)`. Each one queues an event that the engine applies
  under its own rules (armor, Aura, caps). Scripts never write Health directly.

**Hook order** (my call): `before_hit` runs on the attacker, then on the defender. After damage,
`on_hit` runs on the attacker, then `on_damaged` on the defender. Damage requested by a hook goes
through the same pipeline and fires hooks again, up to a depth of 3, after which it's applied
without hooks. That keeps reflect-style semblances possible without loops.

**Sandbox:** no `load()` of other files, at least for now (a shared helpers file is the builder's
call). Every hook call has a step limit (`thread.SetMaxExecutionSteps`). A script error or a
script that hits the limit aborts the fight with a clear error naming the card, hook and turn. In
the simulator and tests, this is a failure.

**Loading:** each script is compiled once when cards load. The engine checks that every attack
`script:` name and `semblance` exists as a function, and that hook names are spelled correctly
(an unknown top-level function starting with `on_` is an error). Then it runs a short smoke-test
fight for every card against a reference dummy, with fixed seeds and every choice used at least
once. Any error stops startup, as `ParseCards` does today.

## Engine shape

- Package `internal/duel` (builder's call to move it under `pkg/` instead).
- `New(a, b Fighter, seed uint64, rules Rules) *Fight`. A `Fighter` is a card definition plus its
  computed stats.
- `fight.Choices(player)` lists the legal choices (affordable Aura, cooldowns, stun).
- `fight.Resolve(choiceA, choiceB) ([]Event, error)` plays one turn and returns ordered events
  (attack, dodge, damage split between Aura and Health, status applied or expired, log line,
  knockout). Discord will later render these events; the simulator prints them.
- `fight.Result()` gives the winner, the end reason and the number of turns.
- All randomness comes from one seeded generator (`math/rand/v2` PCG). Same seed and same choices
  give identical events.
- Per-fight script state holds only plain values (int, float, bool, string), so a later step can
  save fights to the database.

## Simulator: `cmd/duelsim`

- `duelsim fight ruby adam --seed 1`: one fight with the full event log.
- `duelsim bench ruby adam -n 10000 --policy greedy`: win rate, average number of turns, share of
  damage by source.
- `duelsim matrix --policy greedy`: every card against every other card, as a win-rate table.
- `duelsim check`: the load-time validation and smoke tests, for CI.
- Policies for picking moves: `random` and `greedy` (best expected value this turn). More can come
  later.
- Fighters are built at a chosen `--level`, `--iv`, `--rarity` and `--buffs`, through the same
  stats function the bot uses.

## Testing

- Engine unit tests: damage formula, Aura absorbing damage, dodge, stun, statuses, turn order,
  turn cap.
- A replay test: the same seed and choices produce identical events.
- Script tests: an undeclared state read fails at load or in the smoke test, the step limit
  aborts a script that loops forever, and Adam's stored damage builds up and releases.
- `duelsim check` runs on the real `cards/yml` in the test suite.

## Left to the builder

- All numeric constants (Aura regeneration, dodge curve, turn cap, step limit).
- How statuses stack, if the default above turns out poorly in the simulator.
- `internal/` or `pkg/`, and the internal layout of the engine.
- Exact event types and fields.
- What the greedy policy considers "expected value".
- Whether to keep exactly four attacks per card.

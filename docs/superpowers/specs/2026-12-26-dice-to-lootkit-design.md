# Replace internal/dice with lootkit

Follows the lootkit migration (#178) and needs lootkit v0.2.0 (`docs/superpowers/specs/2026-12-26-lootkit-v0.2-design.md` in the lootkit repo).

## Goal

Delete `internal/dice`. Every roll it served draws from lootkit, from one source built at the composition root and passed down explicitly, like the fight engines. No package global rolls anymore, and tests seed their own source instead of `dice.Seed`.

## The source

`app.New` builds `lootkit.Locked(rand.NewPCG(seed, 0))` with a time seed and hangs it on `deps.Deps` as `Rand lootkit.Source`. Domain packages take it through their own `Deps`, per the existing rule that only `commands`, `web`, `builder` and `app` see `deps.Deps`:

| Package | Receives it as | Rolls |
|---|---|---|
| `drops` | `Deps.Rand` | chat drop table |
| `commands/rewards` | `deps.Deps.Rand` | daily table |
| `notifications` | `Deps.Rand` | level up tables, special box pick |
| `lootbox` | `OpenRequest.Rand`; `Roll`, `OpenBox`, `Pick` take `r lootkit.Source` first | card picks, IV, rarity |
| `missions` | `Deps.Rand` (replaces the time seeded rand per expedition) | expedition tables |
| `pve` | `Deps.Rand` | solo Grimm pick, Grimm rarity |
| `arenas` | `Deps.Rand` | spawn roll, boss pick |

A nil `Rand` is a construction error (`NewEngine`, `arenas.New` and the workers refuse it), not a silent fallback: a forgotten wire must fail at start, not roll from a zero source.

## Stats dice

The IV and rarity dice become lootkit float distributions in `lootbox`, next to the tiers that use them:

- IV: `Reflect(NormalFloat(mean, 15), 0, 100)`, means 50, 55, 62 per tier.
- Rarity: `Reflect(ExponentialFloat(rate), 0, 100)`, rates 0.1, 0.09, 0.08, mapped as today: `ceil(x / (100/6)) - 1`, then the tier floor.
- `pve` rolls a Grimm's rarity with the classic tier's rarity dist.

Decision for review: `Reflect` replaces dice's reconciliation loop, which nudged an out of range roll back by repeated `|N(0, 1)|` steps until it landed in [0, 100]. That loop consumed a variable number of values and had no closed form; mirroring at the bound keeps the same shape (no mass piled on 0 or 100) for one fixed draw. Out of range rolls are rare at these parameters (about 0.6% of limited tier IV rolls pass 100, 2.5 sd above its mean, and fold back near it as before; rarity rolls pass 100 at most e^-8 of the time), so the published odds should move by sampling noise only; the rulebook diff shows it.

## Picks

`dice.RandN` callers become lootkit tables or a direct `Uniform(...).Int(r)`:

- Arena spawn: `Uniform(0, 99)` against the spawn rule, as `RandN(0, 100)` did.
- Arena boss: `OneOf(Weight(1, limited pick), Weight(1, any pick))` when a limited Grimm exists, each a `OneOfBy` with weight 1 over sorted ids.
- Solo Grimm: `OneOfBy` over the Grimm ids, sorted. Today they come from map iteration, so the pick is not replayable even with a seed; sorting fixes that.

`dice.HasChance` has no callers left and goes with the package.

## Tests

- `dicetest` is replaced by `lootkit/lootkittest` (`At`, `Top`).
- Rulebooks seed `rand.NewPCG(1, 2)` per section instead of `dice.Seed(1)`; seeded sections move by sampling noise, and each commit names them.
- The dice rulebook's dice and spread sections move into the lootbox rulebook, printed with the dists' `String` forms; its helper section (`HasChance`, `RandN`) is dropped.
- A test per package asserts the constructor refuses a nil `Rand`.

## Docs

The player docs quote box odds; verify them against the new lootbox rulebook and fix any that move. The developer docs gain one line under Determinism: live rolls come from `deps.Deps.Rand`, seeded engines (duels, dungeon floors and loot) keep their own seeded sources.

## Out of scope

Seeded engine generators (duel fights, dungeon floors and room loot, the live world) and the upgrade engine's crypto seeded rand stay as they are: they are deterministic or deliberately unpredictable by design. Cosmetic picks on `math/rand` (`/roll`, the confirmation emoji, mission flavor text, pull feed jitter, XP roll) can move to `deps.Deps.Rand` later.

## Order

1. lootkit v0.2.0 (lootkit repo, own PR, tag).
2. This change, one PR after #178 merges, one commit per package.

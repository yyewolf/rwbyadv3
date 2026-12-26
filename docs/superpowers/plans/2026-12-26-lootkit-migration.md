# lootkit migration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move every random loot draw in rwbyadv3 onto `github.com/yyewolf/lootkit` and delete `pkg/loottables`, keeping each site's odds and printing its table into the rulebook.

**Architecture:** Each loot site declares its table with lootkit and rolls it from a `lootkit.Source`: `dice.Source()` (the locked global dice) for live rolls, a scripted source in tests. Rulebook goldens gain an `Explain` section per table. Dungeon loot changes only for floors of a new version 4, so active runs rebuild what they showed.

**Tech Stack:** Go 1.27, lootkit v0.1.0, the repo's rulebook goldens.

**Spec:** lootkit's `docs/superpowers/specs/2026-12-26-lootkit-design.md` (Coverage section, in the lootkit repo). Decisions the spec left open are in Design decisions below, for owner review.

## Design decisions

1. **Daily reward odds become `Percent(89)`.** Today's 89.12% is an accident of the old table (five draws, a nothing entry that wears down, Liens at most once). The amount stays `Clamp(Normal(120*(streak%7+1), 50), 100, 1500)`; lootkit's Normal rounds, so amounts rise half a Lien on average.
2. **The dungeon chest becomes `Amount(boxClassic, Uniform(1, 3))`**. The old coin flips between classic and grimm boxes were kept only to preserve draw order after grimm boxes merged into classic; the drop is identical.
3. **Dungeon loot is versioned with the floor.** `dungeons.FloorVersion` goes to 4 with no layout change; version 1 to 3 rooms keep today's `roomLoot` untouched as `roomLootV3`. Superseded during review: the owner sunset the old loot, since only preprod runs. Every floor rolls the lootkit tables, `FloorVersion` stays 3, and `roomLootV3` with its pin is gone.
4. **No player line.** Every distribution keeps its range and odds (the daily chance moves 0.12 points). Commits carry no `player:` line.
5. **Out of scope:** the IV and rarity dice in `lootbox.Roll` and `pve`, the arena and Grimm opponent picks. They are not loot tables.

## Global Constraints

- lootkit pinned at `v0.1.0` in go.mod (Task 1 tags it).
- Go commands run with `-p 1` (`go test -p 1 ./...`); the box OOMs otherwise.
- Never copy an import path from displayed tool output: the GitHub owner is redacted. Insert internal imports with the prefix read from a neighboring file by script; lootkit's path is `github.com/yyewolf/lootkit`, added by `go get`.
- Rulebook changes ship through `go test -p 1 <pkg> -run TestRulebook -update`, and the commit body says which sections changed. Sections not about the migrated site must stay byte identical in the diff.
- Comments explain intent in prose; commits are conventional and lowercase with no dashes in copy (`refactor(drops): ...`).
- Every table a package rolls is a package level function `xxxTable(...) lootkit.Entry[...]` so its rulebook can `Explain` it.
- CI must stay green: `go vet`, `go test -race` on the concurrent packages, antvet unaffected.

## Review Focus

1. Concurrent rolls from `dice.Source()` (chat drops, level ups and box opens at once): no race, under `go test -race ./internal/dice`. Test in Task 1.
2. A level 1 player levelling up: `Uniform(1, isqrt(1))` is `Uniform(1, 1)`, never a constructor panic; level 0 must not panic either. Test in Task 4.
3. A mission or hunt whose boxes do not fit: the backpack cap still drops the overflow and sets `BoxesDropped`. Test in Task 5.
4. A set box for a set no card carries, and a card map with no eligible card: `Pick` still falls back and still returns nil, never panics on an empty OneOf. Test in Task 6.
5. A version 3 run rebuilt after the deploy shows the exact pickups it showed before. Test in Task 7.

---

### Task 1: lootkit dependency and dice.Source

**Files:**
- Modify: `go.mod`, `go.sum`, `internal/dice/calcs.go`
- Create: `internal/dice/source_test.go`, `internal/dice/dicetest/dicetest.go`, `internal/dice/dicetest/dicetest_test.go`

**Interfaces:**
- Produces: `func dice.Source() lootkit.Source`, an adapter over the package `r` whose `Uint64` returns `r.Uint64()`; `func dicetest.At(fs ...float64) lootkit.Source`, a source replaying values whose lootkit float is each f in turn, cycling (value `uint64(f * (1 << 53)) << 11`); `const dicetest.Top = 1 - 1.0/(1<<53)`, the largest float a source can yield, which reaches the top of every `Uniform` and misses every `Chance` below 1.

- [ ] **Step 1:** In the lootkit repo, tag `v0.1.0` on main and push the tag (owner approved in chat). In rwbyadv3: `go get github.com/yyewolf/lootkit@v0.1.0`.
- [ ] **Step 2: Write failing tests.** `TestSourceReplays` (dice): after `dice.Seed(1)`, 5 `Source().Uint64()` values; after `dice.Seed(1)` again, the same 5. `TestSourceConcurrent`: 8 goroutines × 1000 `Uint64` under `-race`. `TestAt` (dicetest): rolling `lootkit.Chance(0.5, lootkit.Item(1))` from `At(0.49)` hits and from `At(0.5)` misses; `At(0.25, 0.75)` cycles; `lootkit.Uniform(54, 1412)` from `At(Top)` is 1412.
- [ ] **Step 3: Run** `go test -p 1 -race ./internal/dice/...`. Expected: FAIL, undefined.
- [ ] **Step 4: Implement** both. `dicetest` imports nothing from the game.
- [ ] **Step 5: Run** the same. Expected: PASS.
- [ ] **Step 6: Commit** `build: depend on lootkit, expose the dice as a lootkit source`.

### Task 2: chat drops

**Files:**
- Modify: `internal/drops/drops.go`, `internal/drops/drops_test.go`, `internal/drops/rules_test.go`, `internal/drops/testdata/rules.golden`

**Interfaces:**
- Consumes: `dice.Source`, `dicetest.At`.
- Produces: `func dropTable() lootkit.Entry[models.LootBoxType]` = `Chance(ChancePermille/1000.0, OneOf(Weight(100-RarePct, Item(LootBoxClassic)), Weight(RarePct, Item(LootBoxRare))))`; `func Roll(r lootkit.Source) (models.LootBoxType, bool)` replacing `Roll(drop, rare int)`; `MaybeDrop` calls `drop(ctx, d, ..., Roll(dice.Source()))`, so `drop` takes the rolled `(models.LootBoxType, bool)` instead of two ints.

- [ ] **Step 1: Rewrite `TestRoll`** over scripted sources: `At(0.0149, 0)` drops classic; `At(0.0149, 0.95)` drops rare; `At(0.015)` drops nothing. Update the `drop` tests to pass the rolled pair.
- [ ] **Step 2: Run** `go test -p 1 ./internal/drops`. Expected: FAIL, signature mismatch.
- [ ] **Step 3: Implement.** Keep the three constants; the table derives from them.
- [ ] **Step 4: Add** a rulebook section `Chat drop table` with `lootkit.Explain(dropTable())`; run with `-update`; the existing three lines are unchanged in the diff.
- [ ] **Step 5: Run** `go test -p 1 ./internal/drops`. Expected: PASS.
- [ ] **Step 6: Commit** `refactor(drops): roll chat drops from a lootkit table`.

### Task 3: daily reward, and delete pkg/loottables

**Files:**
- Modify: `internal/commands/rewards/daily.go`, `internal/commands/rewards/daily_rules_test.go`, `internal/commands/rewards/testdata/daily_rules.golden`
- Delete: `pkg/loottables/` (with `gio trash`)

**Interfaces:**
- Produces: `func dailyTable(streak int64) lootkit.Entry[string]` = `Chance(Percent(89), Amount("liens", Clamp(Normal(float64(120*(streak%7+1)), 50), 100, 1500)))`; `func dailyLiens(r lootkit.Source, streak int64) int` (the `Count` of `"liens"`). The `liens` type, `newLiens`, `dailyLoot` and `liensTotal` go away; the command rolls `dailyLiens(dice.Source(), daily.Streak)`.

- [ ] **Step 1: Change the rulebook test** to `dailyLiens` over `dice.Seed(1)` and `dice.Source()`, and add a section `Daily table, streak day 1 and 7` with `Explain(dailyTable(0))` and `Explain(dailyTable(6))`.
- [ ] **Step 2: Run** `go test -p 1 ./internal/commands/rewards -run TestRulebook`. Expected: FAIL, undefined.
- [ ] **Step 3: Implement**, then delete `pkg/loottables`; `go build -p 1 ./...` must pass with no reference left (`grep -rn loottables --include=*.go .` prints nothing).
- [ ] **Step 4: Run with `-update`** and check the diff: chance near 89%, every streak's min stays 100 (the clamp), means within one Lien of today's.
- [ ] **Step 5: Run** `go test -p 1 ./internal/commands/rewards`. Expected: PASS.
- [ ] **Step 6: Commit** `refactor(daily): roll the daily reward from lootkit, drop pkg/loottables`, body naming the golden change and decision 1.

### Task 4: player level up rewards

**Files:**
- Modify: `internal/notifications/playerLevelUp.go`, `internal/notifications/playerLevelUp_test.go`, `internal/notifications/rules_test.go`, `internal/notifications/testdata/rules.golden`

**Interfaces:**
- Produces: `type levelLoot string` with `boxLoot`, `rareLoot`, `liensLoot`, `dustLoot`, `backpackLoot`; `func levelTable(level int64) lootkit.Entry[levelLoot]` for one gained level: `All(Chance(Percent(12.5), Amount(boxLoot, Uniform(1, n))), Chance(Percent(6.5), Amount(rareLoot, Uniform(1, n))), Amount(liensLoot, Uniform(54, 206+6*(level+1))))` with `n = max(1, int(math.Sqrt(float64(level))))`, and when `level%10 == 0` also `Item(dustLoot), Chance(Percent(17.5), Item(dustLoot)), Chance(Percent(10), Item(backpackLoot))`; `func rollRewards(r lootkit.Source, level, levelBefore int64, now time.Time) PlayerLevelUpRewards` rolls `levelTable(level-i)` per gained level and keeps the every 25th level `lootbox.Pick` after it. The `rollIntn`/`rollInt63n` hooks go away; the worker passes `dice.Source()`.

- [ ] **Step 1: Rewrite tests.** `TestEveryTenLevelsPaysDust` rolls from `At(Top)` (every chance misses) instead of the probed seed 2987, same cases and expectations. The Liens bounds section rolls each level from `At(0)` (min) and `At(Top)` (max): the printed bounds must equal today's (`level 2: 54..224` through `level 200: 54..1412`). New `TestLevelOneAndZero`: `rollRewards(src, 1, 0, now)` and `levelTable(0)` do not panic (Review Focus 2). Add a section `Level table at levels 9 and 10` with `Explain`.
- [ ] **Step 2: Run** `go test -p 1 ./internal/notifications`. Expected: FAIL, signature mismatch.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run with `-update`**: the bounds and dust sections are byte identical; only the seeded totals and the new Explain section change.
- [ ] **Step 5: Run** `go test -p 1 ./internal/notifications`. Expected: PASS.
- [ ] **Step 6: Commit** `refactor(levels): roll level up rewards from lootkit tables`.

### Task 5: missions and hunts

**Files:**
- Modify: `internal/missions/rewards.go`, `internal/missions/rewards_test.go`, `internal/missions/rules_test.go`, `internal/missions/testdata/rules.golden`, `internal/missions/worker.go`

**Interfaces:**
- Produces: `type expeditionLoot string` with `liensLoot`, `classicLoot`, `rareLoot`, `failedLoot`; `func expeditionTable(kind models.ExpeditionKind, cardLevel int64) lootkit.Entry[expeditionLoot]`: a mission is `All(Amount(liensLoot, Add(Uniform(liensMin, liensMax), liensPerLevel*min(cardLevel, liensLevelCap))), Chance(Percent(missionClassicBoxChance), Item(classicLoot)))`; a hunt is `OneOf(Weight(huntFailureChance, Item(failedLoot)), Weight(100-huntFailureChance, All(Amount(liensLoot, Scale(Add(...same...), huntRewardMultiplier)), Chance(Percent(huntClassicBoxChance), Item(classicLoot)), Chance(Percent(huntRareBoxChance), Item(rareLoot)))))`. `rollRewards(r lootkit.Source, kind, cardXP, cardLevel, boxesLeft)` keeps its result type, the XP rules and the backpack cap; the worker keeps its own time seeded rand.

- [ ] **Step 1: Rewrite `TestRollRewards`** on scripted sources instead of probed seeds, same nine cases and wants except Liens, which follow from the script as `(80 + floor(f * 121) + 10 * min(level, 100))`, times 3 for a hunt, with a comment per case showing the sum. Values are consumed in table order: a mission takes the Liens value then the box chance, so `At(0.5, 0.5)` at level 10 pays 240 Liens and no box, `At(0.5, 0.05)` adds a classic box; a hunt takes the OneOf value first, so `At(0.05)` fails, `At(0.5, 0.5, 0.1, 0.01)` at level 1 pays 450 Liens plus a classic and a rare box, `At(0.5, 0.5, 0.9, 0.01)` only the rare box. The backpack cases keep `boxesLeft` 0 and 1 (Review Focus 3).
- [ ] **Step 2: Run** `go test -p 1 ./internal/missions`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run with `-update`**: the `Expeditions` and `Mission liens bounds` sections stay byte identical; the seeded rewards section moves by sampling noise only (fail 10%, classic near 10% and 22.2%, rare near 4.3%). Add a section with `Explain` of both tables at card level 10.
- [ ] **Step 5: Run** `go test -p 1 ./internal/missions`. Expected: PASS.
- [ ] **Step 6: Commit** `refactor(missions): roll expedition rewards from lootkit tables`.

### Task 6: card box picks

**Files:**
- Modify: `internal/lootbox/pick.go`, `internal/lootbox/rules_test.go`, `internal/lootbox/testdata/rules.golden`, plus any `internal/lootbox/*_test.go` asserting probed seeds

**Interfaces:**
- Produces: `func pickTable(cs map[string]*cards.Card, setID string, now time.Time) lootkit.Entry[*cards.Card]`, nil when no card is eligible: `OneOfBy(families, familyWeight, func(f *family) Entry { return OneOfBy(f.members, memberWeight, lootkit.Item[*cards.Card]) })` over the same sorted families and members as today; `Pick` keeps its signature and rolls `pickTable` from `dice.Source()`. `weightedPick` goes away.

- [ ] **Step 1: Write failing tests.** `TestPickTableOrder`: the same card map gives the same `Explain(pickTable(...))` across 20 builds (map order never leaks). `TestPickEmpty`: an empty map returns nil and a set no card carries falls back, no panic (Review Focus 4). Existing tests keep their assertions.
- [ ] **Step 2: Run** `go test -p 1 ./internal/lootbox`. Expected: FAIL, `pickTable` undefined.
- [ ] **Step 3: Implement.** Update the `Pick` doc comment (it names `dice.RandN`).
- [ ] **Step 4: Run with `-update`**: the tier roll and newness sections are byte identical (they use `Roll`, not `Pick`); pick shares move by sampling noise only (scarcity 3 stays 100%).
- [ ] **Step 5: Run** `go test -p 1 ./internal/lootbox ./internal/notifications`. Expected: PASS.
- [ ] **Step 6: Commit** `refactor(lootbox): pick cards from lootkit tables`.

### Task 7: dungeon room loot, floor version 4

**Files:**
- Modify: `internal/dungeons/floor.go`, `internal/dungeons/frozen_test.go`, `internal/live/run_loot.go`, `internal/live/run_loot_test.go`, `internal/live/rules_test.go`, `internal/live/testdata/*.golden`

**Interfaces:**
- Produces: `Floor.Version int`, set by `GenerateVersion` (not hashed by the frozen test, so shipped fingerprints hold); `FloorVersion = 4`; `func markerTable(marker byte, scale float64, secret bool) lootkit.Entry[string]` over pickup kinds: `'g','G','f','B'` → `Amount(kindLiens, Scale(Uniform(10, 40), scale))`; `'$'` → `Amount(kindLiens, Scale(Scale(Uniform(30, 120), scale), 2 if secret else 1))`; `'C'` → `Amount(kindBoxClassic, Uniform(1, 3))`; `'o'` → `OneOf(Weight(1, Amount(kindLiens, Uniform(100, 450))), Weight(1, Amount(kindBoxClassic, Uniform(1, 3))))`; `'*'` → `All(Item(kindDust), Chance(dungeons.DustDoubleChance, Item(kindDust)))`; plus `secretTable() = Chance(rareBoxChance, Item(kindBoxRare))`. `roomLoot` dispatches on `r.floor.Version`: below 4 calls `roomLootV3` (today's body, renamed, unchanged); 4 and up rolls the tables in marker order from the same `rand.New(rand.NewSource(fr.Seed ^ lootSeed))`, assigning ids and positions exactly as today.

- [ ] **Step 1: Write failing tests.** `TestShippedFloorsFrozen` gains version 4 with version 3's fingerprint `0x7eaf7e47f7d01cdf` (no layout change). `TestV3LootUnchanged`: for seeds 1..50, `roomLoot` of every room of a version 3 floor equals a fixture captured from today's code into `testdata/loot_v3.golden` before any edit (Review Focus 5; capture it first, in this step). `TestV4LootRanges`: version 4 rooms' pickups stay in each table's range (kill 10..40×scale, chest 1..3, offer liens 100..450 or boxes 1..3, dust 1..2).
- [ ] **Step 2: Run** `go test -p 1 ./internal/dungeons ./internal/live -run 'Frozen|Loot'`. Expected: FAIL on version 4 and the new tests.
- [ ] **Step 3: Implement.** Add a rulebook section printing `Explain` of each marker table at difficulty 0.
- [ ] **Step 4: Run with `-update`** for `internal/live`: `dungeon_replay` and `dungeon_balance` may move (new runs are version 4); the `Loot scale` section is byte identical. Read the balance diff: no pilot's outcome class changes (a strong card still survives).
- [ ] **Step 5: Run** `go test -p 1 -race ./internal/dungeons ./internal/live`. Expected: PASS.
- [ ] **Step 6: Commit** `feat(dungeons): floor version 4 rolls room loot from lootkit tables`, body naming decisions 2 and 3.

### Task 8: whole repo gate and PR

- [ ] **Step 1: Run** `go vet -p 1 ./...`, `go vet -vettool="$(go tool -n antvet)" ./...`, `go test -p 1 ./...`, `go test -p 1 -race ./internal/live ./internal/dice`. Expected: all PASS.
- [ ] **Step 2:** `grep -rn "dice.RandN\|HasChance" internal/{drops,notifications,lootbox}` prints nothing; `grep -rn loottables --include=*.go .` prints nothing.
- [ ] **Step 3:** Open the PR `refactor: move loot onto lootkit`, body listing every golden that changed and why, and the design decisions. No `player:` line (decision 4).

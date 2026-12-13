# Duel Engine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A 1v1 duel engine with no Discord or database code, cards with attacks and Starlark semblances, stats computed when needed, load-time checks, and a `duelsim` balancing CLI.

**Architecture:** `internal/cards` gains the new card format (attacks, Aura, semblance, script, declared state), deep variant merging and a pure `ComputeStats`. A new `internal/duel` package holds the rules engine (`fight.go`, `damage.go`, `status.go`), the Starlark layer (`script*.go`), and the startup smoke test (`check.go`). `cmd/duelsim` drives the engine. The bot runs the check after loading cards.

**Tech Stack:** Go 1.27, `gopkg.in/yaml.v3` (already used), `go.starlark.net` (new), `math/rand/v2` PCG, stdlib `flag`.

**Spec:** `docs/superpowers/specs/2026-12-12-duel-engine-design.md`

## Global Constraints

- Module `github.com/yyewolf/rwbyadv3`, Go 1.27. The only new dependency is `go.starlark.net`.
- The engine package imports nothing from `internal/models`, Discord, or the database.
- All randomness in a fight comes from one `rand.New(rand.NewPCG(seed, seed))`. Scripts reach it only through `ctx.roll` and `ctx.randint`.
- Scripts never write Health or Aura directly. Every effect goes through the engine's pipeline.
- Per-fight script state holds only int, float, bool and string values.
- 1v1 only. No `/duel` command, no persistence, no rewards.
- Card files live in the `cards/` submodule (`rwbyadv3-data`). Card changes are committed **inside the submodule** first, then the submodule pointer is committed here. Never push either repo.
- Default rule values (`DefaultRules()`): `AuraRegenPct 5`, `DodgeBase 5`, `DodgePerSpeed 2`, `DodgeCap 30`, `TurnCap 50`, `StepLimit 100_000`, `HookDepth 3`, `AttacksPerCard 4`.

## Review Focus

1. **Both fighters could die in the same turn.** Expect a deterministic outcome. The fight ends at the first knockout during an action, so the later action never happens. Burn ticks for both fighters at turn start are applied together and then checked: if both reach 0, it's a draw. Test: `TestSimultaneousKnockout` in Task 4.
2. **A fighter has no legal choice** (all attacks on cooldown or too expensive). Expect `Choices` to never be empty: the cheapest attack with no cooldown is always allowed, and the check rejects a card where no attack has `aura_cost: 0` and no cooldown. Tests: `TestChoicesNeverEmpty` (Task 3), `TestValidateNeedsFreeAttack` (Task 1).
3. **`Resolve` called with an illegal choice or after the fight ended.** Expect an error and no state change. Test: `TestResolveRejectsIllegal` in Task 3.
4. **A variant overrides one attack field or one stat.** Expect the other attacks and stats to be inherited, not zeroed. Test: `TestVariantDeepMerge` in Task 1.
5. **A script error halfway through a fight.** Expect `Resolve` to return an error naming the card id, the hook and the turn, and the fight to be marked ended with reason `EndScriptError`. Test: `TestScriptErrorNamesCardHookTurn` in Task 5.

---

### Task 1: Card format, deep variant merge, validation, existing cards get attacks

**Files:**
- Modify: `internal/cards/parser.go` (replace the struct, `doVariants`, add `LoadCards`)
- Create: `internal/cards/validate.go`
- Create: `internal/cards/testdata/valid/{base.yaml,base.star}`, `internal/cards/testdata/invalid/*.yaml`
- Modify: `internal/cards/parser_test.go`
- Modify (submodule): `cards/yml/ruby.yaml`, `cards/yml/nora.yaml`

**Interfaces:**
- Produces:
  ```go
  type BaseStats struct { Health, Aura, Armor, Damage, Healing, Speed int } // yaml tags lower-case
  type Effect struct { Status string; Target string /* "self"|"foe" */; Strength, Turns int; Stat string /* buff/debuff only: damage|armor|speed|healing */ }
  type Attack struct {
      ID, Name string
      Power, Speed, Stun, Heal int          // Power, Stun, Heal are percentages
      AuraCost int `yaml:"aura_cost"`; AuraGain int `yaml:"aura_gain"`
      Cooldown int
      Effects []Effect
      Script string                          // name of a function in the card's script
  }
  type Semblance struct { Name, Desc string; AuraCost int `yaml:"aura_cost"`; Speed int }
  type Card struct {
      ID, Name string; Type CardType; Team string; Categories []string
      BaseStats BaseStats `yaml:"base_stats"`
      Attacks []Attack; Semblance *Semblance
      Script string                 // path relative to the card file, as written in YAML
      ScriptSource string `yaml:"-"` // file contents, read at load
      State map[string]any          // declared state with default values
      Parent *Card `yaml:"-"`; Variants []*Card
  }
  func LoadCards(location string) (map[string]*Card, error)
  func ParseCards(location string) // unchanged behaviour: calls LoadCards, logs and os.Exit(1) on error, sets Cards
  var Statuses = []string{"burn", "bleed", "guard", "buff", "debuff", "stun"}
  ```
- Variant YAML uses the same keys. A variant's `attacks` entries are matched to the parent's by `id`: listed fields override, unlisted fields are inherited. Order follows the parent.

- [x] **Step 1: Write failing tests** in `internal/cards/parser_test.go`, loading `testdata/`:
  - `TestLoadValid`: `LoadCards("testdata/valid")` returns no error; card `base` has 4 attacks, `BaseStats.Aura == 80`, and `ScriptSource` is not empty.
  - `TestVariantDeepMerge`: variant `base/alt` sets only `base_stats.damage: 99` and `attacks: [{id: a1, power: 10}]`. Assert `Damage == 99`, `Health` equals the parent's, attack `a1` has `Power == 10` and the parent's `Name`, and the other 3 attacks equal the parent's.
  - `TestValidateErrors` (table): each file in `testdata/invalid/` returns an error containing the given text: `wrong_attack_count.yaml` → `"4 attacks"`, `dup_attack.yaml` → `"duplicate attack"`, `no_aura.yaml` → `"aura"`, `bad_status.yaml` → `"unknown status"`, `bad_state.yaml` (a list as default) → `"state"`, `missing_script_file.yaml` → `"script"`.
  - `TestValidateNeedsFreeAttack`: a card where every attack has `aura_cost > 0` or `cooldown > 0` gives an error containing `"free attack"`.
  - `TestRealCards`: `LoadCards("../../cards/yml")` returns no error.
- [x] **Step 2:** Run `go test ./internal/cards/`. Expected: FAIL (compile errors or assertions).
- [x] **Step 3: Implement.** `LoadCards` reads `.yml`/`.yaml` files, reads `Script` relative to the card file into `ScriptSource`, runs `doVariants` (deep merge as above, replacing the reflection loop), then `validate(card)` for every card, including variants. Return errors wrapped with the card id. Validation: `AttacksPerCard` is a constant 4; attack ids are unique; `Aura > 0` and `Health > 0`; statuses are in `Statuses`; `buff`/`debuff` have a valid `Stat` and other statuses have none; `Target` is `self` or `foe`; state values are int, float64, bool or string; there is at least one attack with `AuraCost == 0 && Cooldown == 0`. Duplicate card ids are still errors.
- [x] **Step 4: Update the real cards** in the submodule. Give `ruby.yaml` and `nora.yaml` an `aura` stat (around 40-50% of Health) and 4 attacks with distinct roles: a strong hit, a fast stun, a guard (`power: 0`, `aura_gain`, and a self `guard` effect), and a costly finisher (`aura_cost`). At least one attack must be free. No `semblance` or `script` yet: those come in Task 8.
- [x] **Step 5:** Run `go test ./internal/cards/ && go build ./...`. Expected: PASS, build OK.
- [x] **Step 6: Commit** in the submodule (`git -C cards commit -am "feat: add attacks and aura to ruby and nora"`), then here: `git add internal/cards cards && git commit -m "feat(cards): attacks, aura, semblance and script fields with deep variant merge"`.

### Task 2: Stats computed when needed

**Files:**
- Create: `internal/cards/stats.go`, `internal/cards/stats_test.go`
- Modify: `internal/models/card.go` (`GenerateStats` delegates, display at lines 90-94 uses computed stats)

**Interfaces:**
- Consumes: `cards.Card`, `cards.BaseStats` (Task 1).
- Produces:
  ```go
  // Stats are a fighter's effective stats. Same fields as BaseStats.
  type Stats = BaseStats
  func ComputeStats(def *Card, level int64, iv float64, rarity, buffs int) Stats
  func (c *models.Card) ComputedStats() cards.Stats
  ```

- [x] **Step 1: Write failing tests** in `stats_test.go`:
  - `TestComputeStatsMatchesLegacy`: for a card with base `{Health 175, Armor 15, Damage 52, Healing 0, Speed 5}`, at `level 10, iv 50, rarity 2, buffs 1`, each of Health, Armor, Damage, Healing and Speed equals the value of the current formula in `models.Card.GenerateStats` (copy the formula into the test as the expected value).
  - `TestComputeStatsAura`: Aura is `int(base.Aura + 10*level*(iv/100)*2^(rarity/6.0)*3^(buffs/9.0))`. Check `level 0` → base Aura, and one non-zero case.
- [x] **Step 2:** Run `go test ./internal/cards/ -run ComputeStats`. Expected: FAIL.
- [x] **Step 3: Implement** `ComputeStats` (move the formula from `models.Card.GenerateStats`; Aura uses the coefficients above). `models.Card.ComputedStats()` calls it with the card's `Level`, `IndividualValue`, `Rarity`, `Buffs`. `GenerateStats` keeps its signature (still used by the insert in `open.go`) and builds `CardStats` from `ComputeStats`. `Message()` displays `ComputedStats()` and adds an `Aura :` line. Leave `GiveXP` and the `card_stats` table untouched.
- [x] **Step 4:** Run `go test ./internal/... && go build ./...`. Expected: PASS.
- [x] **Step 5: Commit:** `feat(cards): compute stats when needed, including aura`.

### Task 3: Engine core: fight state, choices, turn order, damage, Aura, dodge, stun, heal, cooldowns, end of fight

**Files:**
- Create: `internal/duel/{rules.go,fight.go,damage.go,event.go}`, `internal/duel/fight_test.go`, `internal/duel/helpers_test.go` (test card builders)
- Modify: `go.mod` is not touched in this task.

**Interfaces:**
- Consumes: `cards.Card`, `cards.Attack`, `cards.Stats` (Tasks 1-2).
- Produces:
  ```go
  type Side int // 0 or 1
  type Rules struct { AuraRegenPct, DodgeBase, DodgePerSpeed, DodgeCap, TurnCap int; StepLimit uint64; HookDepth int }
  func DefaultRules() Rules
  type Fighter struct { Card *cards.Card; Stats cards.Stats } // Task 5 adds an unexported program field
  func NewFighter(card *cards.Card, stats cards.Stats) Fighter // no script; Task 5 adds Library.Fighter
  type Choice struct { Attack string; Semblance bool }
  type EndReason int // EndNone, EndKnockout, EndTurnCap, EndScriptError
  type Result struct { Winner int /* 0, 1, or -1 for a draw */; Reason EndReason; Turns int }
  type EventKind string // "turn", "action", "stunned", "dodge", "damage", "heal", "aura", "status", "expire", "log", "knockout", "end"
  type Event struct { Turn int; Kind EventKind; Actor, Target Side; Attack, Status, Source, Text string; Amount, AuraDamage, HealthDamage int }
  func New(a, b Fighter, seed uint64, rules Rules) (*Fight, error)
  func (f *Fight) Choices(s Side) []Choice
  func (f *Fight) Resolve(a, b Choice) ([]Event, error)
  func (f *Fight) Result() (Result, bool)
  func (f *Fight) Snapshot(s Side) FighterView // Health, MaxHealth, Aura, MaxAura, effective Stats, Statuses []StatusView
  ```
- Rules this task pins (spec "Combat rules"):
  - **Turn start:** turn number +1, each fighter regains `MaxAura*AuraRegenPct/100` Aura (capped at max).
  - **Order:** priority = attack `Speed` (or semblance `Speed`) + fighter `Speed`, highest first; ties by `rng.IntN(2)`.
  - **Action:** a fighter at 0 Health does not act. Pay `AuraCost`. If `Power > 0`, roll dodge with chance `clamp(DodgeBase + DodgePerSpeed*(defender.Speed - attacker.Speed), 0, DodgeCap)`. On a hit: `raw = Power*Damage/100`, then `raw*100/(100+Armor)` (integer division). Damage goes to Aura first, then Health. Then roll `Stun`%. Then heal self `Heal*Healing/100`, capped. Then `AuraGain`. Then `Effects` (Task 4).
  - **Stun:** the stunned fighter's next action is replaced by a `stunned` event. A fighter whose last action was lost to a stun cannot be stunned again that turn or the next.
  - **Cooldown N:** after use, the attack is missing from `Choices` for the next N turns.
  - **Legal choices:** attacks off cooldown with `AuraCost <= Aura`; the semblance if the card has one and `AuraCost <= Aura`. Never empty (validation guarantees a free attack).
  - **End:** after each action, a fighter at 0 Health ends the fight (`EndKnockout`, the other side wins). After the turn, if `turn == TurnCap`, end with `EndTurnCap`: the higher `Health*1000/MaxHealth` wins, equal → draw (`-1`).
  - Choosing the semblance in this task emits an `action` event and pays the cost. Scripted effects come in Task 5.

- [x] **Step 1: Write failing tests** (use `Rules{DodgeBase: 0, DodgeCap: 0, TurnCap: 50, AuraRegenPct: 0}` unless the test is about dodge or regen):
  - `TestDamageFormula`: attacker Damage 50, attack Power 80, defender Armor 25 → 32 damage (`40*100/125`).
  - `TestAuraAbsorbsFirst`: defender Aura 20 takes 32 → event `AuraDamage 20, HealthDamage 12`.
  - `TestTurnOrderBySpeed`: the attack with speed 30 acts before speed 10, whatever the side.
  - `TestDodgeChance`: with `DodgeBase 30, DodgeCap 30`, over 1000 seeded hits the dodge count is between 250 and 350.
  - `TestStunSkipsNextAction` and `TestNoDoubleStun` (100% stun on both turns → the second stun is ignored).
  - `TestCooldownAndAuraCostLimitChoices`.
  - `TestChoicesNeverEmpty`: a fighter with 0 Aura still has the free attack.
  - `TestKnockoutEndsFight` and `TestTurnCapHealthShare` (`TurnCap 3`).
  - `TestResolveRejectsIllegal`: an unknown attack id, an attack on cooldown, and any `Resolve` after the end each return an error, and `Snapshot` is unchanged.
  - `TestReplay`: two fights with the same seed and the same 20 choices produce `reflect.DeepEqual` events.
- [x] **Step 2:** Run `go test ./internal/duel/`. Expected: FAIL.
- [x] **Step 3: Implement** in `rules.go` (Rules, DefaultRules), `fight.go` (state, New, Choices, Resolve, Result, Snapshot), `damage.go` (hit pipeline: one function `applyDamage(src, dst Side, amount int, opts damageOpts, depth int) []Event` that Task 5 hooks into), `event.go`.
- [x] **Step 4:** Run `go test ./internal/duel/ -race`. Expected: PASS.
- [x] **Step 5: Commit:** `feat(duel): rules engine core`.

### Task 4: Status effects

**Files:**
- Create: `internal/duel/status.go`, `internal/duel/status_test.go`
- Modify: `internal/duel/fight.go`, `internal/duel/damage.go`

**Interfaces:**
- Consumes: Task 3's `Fight` and `applyDamage`.
- Produces: `func (f *Fight) applyStatus(target Side, status string, strength, turns int) []Event` (Task 5's `ctx.apply` calls it) and `func (f *Fight) cleanse(target Side, status string) []Event`. `StatusView{Name string; Strength, Turns int; Stat string}`.
- Pinned behaviour:
  - `burn`: at turn start, `Strength` damage, ignores armor, Aura first, `Source "burn"`.
  - `bleed`: when the fighter acts (even when stunned), `Strength` damage, `Source "bleed"`.
  - `guard`: incoming attack and script damage is multiplied by `(100-Strength)/100`, applied after armor.
  - `buff`/`debuff`: change `Effect.Stat` by `±Strength%` while active.
  - `stun`: `Turns` is ignored; the same as an attack stun, including the no-double-stun rule.
  - Reapplying: `Turns = max(old, new)`, `Strength = max(old, new)`. Buff and debuff are tracked per stat.
  - At turn end every duration goes down by 1; at 0 the status is removed with an `expire` event.
  - YAML `effects` on an attack apply after the hit. Effects targeting `foe` are skipped when the attack was dodged.

- [x] **Step 1: Write failing tests:** `TestBurnTicksAtTurnStart`, `TestBleedTicksOnAction`, `TestGuardReducesAfterArmor` (32 damage with guard 50 → 16), `TestBuffDebuffChangeEffectiveStat` (via `Snapshot`), `TestReapplyKeepsStronger`, `TestExpiry`, `TestFoeEffectSkippedOnDodge`, and `TestSimultaneousKnockout` (Review Focus 1: B acts first and knocks out A, so A's queued action and bleed never happen and B wins; both fighters burned to 0 at the same turn start → draw).
- [x] **Step 2:** Run `go test ./internal/duel/ -run 'Burn|Bleed|Guard|Buff|Reapply|Expiry|Dodge|Simultaneous'`. Expected: FAIL.
- [x] **Step 3: Implement** in `status.go`, and hook into the turn start, action and turn end in `fight.go`.
- [x] **Step 4:** Run `go test ./... -race`. Expected: PASS.
- [x] **Step 5: Commit:** `feat(duel): status effects`.

### Task 5: Starlark scripting

**Files:**
- Create: `internal/duel/{library.go,script.go,script_ctx.go,script_state.go}`, `internal/duel/script_test.go`, `internal/duel/testdata/*.yaml|*.star`
- Modify: `internal/duel/fight.go`, `internal/duel/damage.go`, `go.mod`, `go.sum`

**Interfaces:**
- Consumes: Tasks 1-4.
- Produces:
  ```go
  type Library struct { /* compiled programs by card id */ }
  func NewLibrary(cs map[string]*cards.Card, rules Rules) (*Library, error) // compiles every ScriptSource and validates hook names
  func (l *Library) Fighter(cardID string, stats cards.Stats) (Fighter, error)
  type ScriptError struct { CardID, Hook string; Turn int; Err error } // Error() = "card <id>: <hook> on turn <n>: <err>"
  ```
- Pinned behaviour:
  - Compile with `starlark.ExecFileOptions` and `syntax.FileOptions{}` (no `load`: the thread's `Load` returns an error). Programs are compiled once in `NewLibrary`. Each `Fight` executes them in its own thread to get fresh globals.
  - **Hooks:** `on_turn_start(ctx)`, `before_hit(ctx, hit)`, `on_hit(ctx, hit)`, `on_damaged(ctx, hit)`, `on_death(ctx)`, `semblance(ctx)`, plus every attack's `script` name, called as `fn(ctx)` **after** that attack's YAML resolution. A top-level function starting with `on_` that isn't a known hook is a load error. A card with a `semblance` must define `semblance`, and every `Attack.Script` must exist.
  - **Order:** `before_hit` on the attacker, then the defender (each may set `hit.amount`, an int >= 0). Then damage is applied, then `on_hit` on the attacker, then `on_damaged` on the defender. Damage requested by a hook goes back through `applyDamage` with `depth+1`. At `depth >= HookDepth`, damage is applied without hooks. `on_death` fires once when Health reaches 0, and its effects still apply.
  - **ctx:** `ctx.self`, `ctx.foe` (read-only views from `Snapshot`, plus `.side`), `ctx.turn`, `ctx.state`, `ctx.roll(pct) -> bool`, `ctx.randint(lo, hi) -> int` (inclusive), `ctx.damage(target, amount, pierce_aura=False, ignore_armor=False)`, `ctx.heal(target, amount)`, `ctx.apply(target, status, strength, turns, stat="")`, `ctx.cleanse(target, status)`, `ctx.aura(target, delta)`, `ctx.log(text)`. The target is `ctx.self` or `ctx.foe`; anything else is an error.
  - **hit:** `amount` (read/write in `before_hit`, read-only elsewhere), `source` (attack id, `"semblance"`, `"burn"`, `"bleed"`, or `"script"`), `attacker` (a view).
  - **State:** `ctx.state` is a custom `starlark.HasSetField`. Fields are the YAML `state` keys, initialised to their defaults for each fight. Reading or writing an unknown field, or assigning a different type (an int to an int field; a float field accepts an int), is an error.
  - **Limits:** `thread.SetMaxExecutionSteps(rules.StepLimit)` is reset before every hook call. Exceeding it, or any Starlark error, returns `*ScriptError` from `Resolve`, ends the fight with `EndScriptError` and `Winner -1`, and adds an `end` event.

- [x] **Step 1:** `go get go.starlark.net@latest`.
- [x] **Step 2: Write failing tests** with testdata cards:
  - `TestAdamStoresAndReleases`: Adam (state `taken: 0`, `on_damaged` adds `hit.amount*6//10`, semblance deals `taken` with `pierce_aura=True` then resets) takes hits of 50 and 30 → `taken == 48`. The semblance deals 48 to Health and `taken` returns to 0.
  - `TestUndeclaredStateFails`: a script reading `ctx.state.resetIn` when only `taken` is declared → `*ScriptError` whose message contains `resetIn`.
  - `TestStateTypeEnforced`: assigning `"x"` to an int field → error.
  - `TestStepLimit`: `while True: pass` in `on_turn_start` → `*ScriptError` mentioning the step limit, within 1 second.
  - `TestScriptErrorNamesCardHookTurn` (Review Focus 5): the error string equals `card bad: on_turn_start on turn 1: ...`, and `Result()` returns `EndScriptError`.
  - `TestUnknownHookRejected` (`on_hitt`), `TestMissingSemblanceFn`, `TestMissingAttackScript`, `TestLoadForbidden`: each is a `NewLibrary` error.
  - `TestBeforeHitModifies`: a defender's `before_hit` halving `hit.amount` halves the damage.
  - `TestHookDepthBounded`: two reflect cards (`on_damaged` deals `hit.amount` back) → the exchange stops after `HookDepth` levels and the fight goes on.
  - `TestScriptRandomnessReplays`: a script using `ctx.roll` gives identical events across two runs with the same seed.
- [x] **Step 3:** Run `go test ./internal/duel/ -run 'Adam|State|Step|Script|Hook|Missing|Load|BeforeHit'`. Expected: FAIL.
- [x] **Step 4: Implement.** `Fighter.program` is set by `Library.Fighter`. `New` runs each program's top level in a fresh thread and keeps its globals. `fight.go` calls hooks at the points above.
- [x] **Step 5:** Run `go test ./... -race`. Expected: PASS.
- [x] **Step 6: Commit:** `feat(duel): starlark card scripts`.

### Task 6: Load-time check, wired into the bot

**Files:**
- Create: `internal/duel/check.go`, `internal/duel/check_test.go`
- Modify: `cmd/bot/main.go` (after `cards.ParseCards`, around line 67)

**Interfaces:**
- Consumes: `NewLibrary`, `Library.Fighter`, `cards.ComputeStats`.
- Produces: `func Check(cs map[string]*cards.Card, rules Rules) error`, and a built-in `dummyCard() *cards.Card` (4 plain attacks, no script, stats close to the real cards' averages).
- Behaviour: `NewLibrary`, then for every card at `ComputeStats(level 10, iv 50, rarity 0, buffs 0)`, run 3 fights (seeds 1, 2, 3) on each side against the dummy (as side 0 and as side 1). The card under test picks, round-robin, the first legal choice it hasn't used yet in this fight, and otherwise cycles. The dummy always picks its first legal choice. Each fight runs to its end. Collect every error, joined with `errors.Join`, each naming the card.

- [x] **Step 1: Write failing tests:** `TestCheckPassesValidCards` (testdata Adam + base), `TestCheckCatchesRuntimeStateBug` (a card whose `on_damaged` reads undeclared state passes `NewLibrary`, but `Check` returns an error naming that card), `TestCheckRealCards` (`../../cards/yml` passes).
- [x] **Step 2:** Run `go test ./internal/duel/ -run Check`. Expected: FAIL.
- [x] **Step 3: Implement** `check.go`. In `cmd/bot/main.go`, after `cards.ParseCards(...)`, call `duel.Check(cards.Cards, duel.DefaultRules())`; on error, `slog.Error("Card check failed", "err", err)` and `os.Exit(1)`, as `ParseCards` does.
- [x] **Step 4:** Run `go test ./... && go build ./...`. Expected: PASS.
- [x] **Step 5: Commit:** `feat(duel): smoke-test every card at startup`.

### Task 7: `cmd/duelsim`

**Files:**
- Create: `cmd/duelsim/main.go`, `cmd/duelsim/policy.go`, `cmd/duelsim/report.go`, `cmd/duelsim/main_test.go`

**Interfaces:**
- Consumes: `cards.LoadCards`, `cards.ComputeStats`, `duel.*`.
- Produces: the CLI.
  ```
  duelsim [--cards cards/yml] [--level 10 --iv 50 --rarity 0 --buffs 0] <command>
    fight <a> <b> [--seed 1] [--policy greedy]   one fight, prints every event, then the result
    bench <a> <b> [-n 10000] [--policy greedy]   win % per side, draw %, average turns, damage share by Source per side
    matrix [-n 1000] [--policy greedy]           table of row-vs-column win % for every card
    check                                        duel.Check; exit status 1 on failure
  ```
  - `type Policy func(f *duel.Fight, s duel.Side, rng *rand.Rand) duel.Choice` with `random` and `greedy`. Greedy scores each legal choice by `Power*Damage/100*100/(100+foeArmor) + Heal*Healing/100`, and scores the semblance as `AuraCost*2`. The highest score wins; ties go to the first choice.
  - Benches use seeds `1..n`. The policies' rng is separate from the fight's, seeded with `seed+1_000_000`. Fighter sides alternate between even and odd seeds, so being side 0 isn't an advantage.

- [x] **Step 1: Write failing tests** (calling `run(args []string, stdout io.Writer) int`): `TestFightPrintsEventsAndResult`, `TestBenchDeterministic` (two runs with the same args give identical output), `TestCheckExitCode` (testdata with a broken card → 1), `TestUnknownCardErrors`.
- [x] **Step 2:** Run `go test ./cmd/duelsim/`. Expected: FAIL.
- [x] **Step 3: Implement.** `main` calls `os.Exit(run(os.Args[1:], os.Stdout))`. Use stdlib `flag` with a sub-`FlagSet` per command.
- [x] **Step 4:** Run `go test ./cmd/duelsim/ && go run ./cmd/duelsim bench ruby nora -n 2000`. Expected: PASS and a printed report.
- [x] **Step 5: Commit:** `feat(duelsim): balancing simulator`.

### Task 8: Sample scripted cards

**Files:**
- Create (submodule): `cards/yml/adam.yaml`, `cards/yml/adam.star`
- Modify (submodule): `cards/yml/ruby.yaml`, `cards/yml/nora.yaml` (add semblances and scripts), new `.star` files

**Interfaces:**
- Consumes: the format from Task 1 and the API from Task 5.
- Cards:
  - **Adam Taurus** (`adam`), as in the spec: state `taken`, `on_damaged` stores 60% of damage taken, semblance "Moonslice" releases it with `pierce_aura=True`. Add `cards/img/adam/` only if images already exist for him; otherwise note that images are missing.
  - **Ruby** semblance "Petal Burst": high `speed`; applies a `buff` to her own `speed` (+40%, 2 turns) and then hits for 60% of Damage.
  - **Nora** semblance "Lightning Charge": state `charged: false`. `on_damaged` sets `charged = True` if the hit's source is an attack. The semblance applies `buff damage` +50% for 2 turns, or +100% if charged (then resets it).

- [x] **Step 1:** Write the cards and scripts.
- [x] **Step 2:** Run `go run ./cmd/duelsim check` and `go test ./...`. Expected: exit 0, PASS.
- [x] **Step 3:** Run `go run ./cmd/duelsim matrix -n 2000`. Paste the table into the commit body. If one card's win rate is above 70% against every other card, adjust its numbers (not the engine) and re-run.
- [x] **Step 4: Commit** in the submodule (`feat: adam, scripted semblances for ruby and nora`), then the submodule pointer here (`feat(cards): sample scripted cards`).

# Dust Buffs Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rename gold stars to Dust, let players spend Dust on permanent card buffs (cap 3) from `/buff` and the Activity forge, pay Dust every 10 levels, and add a rare Dust mine room to dungeons whose crystal pays only on a won run.

**Architecture:** A pure `internal/buffs` package holds the cap and price table (rulebook golden) and one transactional `Apply` that both the `/buff` command and a new Activity endpoint call. The dungeon floor generator gains a versioned post pass that turns one dead-end fight room into a `dust` room, so existing seeds and active runs keep their floors; the live run draws a `dust` pickup there, and the payout credits it only on a win.

**Tech Stack:** Go, disgo handlers, `skudra-go/ant` ORM + goose migrations (`task db-migrate`), `internal/rulebook` goldens, huma (web/activity), Svelte 5 runes, Tailwind v4, `@rwby/design-core` tokens (`design/core/css/tokens.css`).

**Spec:** `docs/superpowers/specs/2026-12-19-dust-buffs-design.md`

## Global Constraints

- Currency name: **Dust crystals**, short form **Dust**, icon **✨**. Copy: "1 Dust crystal", "3 Dust crystals". No dashes in copy, conventional lowercase commits (`feat(buffs): ...`).
- `MaxBuffs = 3`; cost of the next buff on a card at n buffs: `Costs = [3]int64{3, 6, 10}` (19 to max).
- Buffs belong to the card (travel with trades, market, auctions). The release payout ignores buffs. No refunds, no removing buffs.
- Level-ups: every 10 levels, **1 Dust guaranteed** plus the existing 17.5% chance of one more.
- `DustRoomChance = 0.10` per floor. Crystal amount 1, or 2 on a 25% roll (`DustDoubleChance = 0.25`) from the room's loot seed.
- **Dust from a dungeon is paid only on a won run.** Knockout, idle abandon and player abandon pay 0 Dust; Liens and boxes keep their current halving.
- Floors: `Generate(seed)` must return exactly today's floor for every seed. The mine pass runs only for `floor_version >= 2`; existing dungeon rows get `floor_version = 1`.
- Shop special box stays at 5 Dust.
- UI: `--ra-*` tokens only, never raw colors in components; respect `prefers-reduced-motion`; prettier on every touched www file.
- Go tests: `go test -p 1 ./...` (parallel builds OOM this box). DB tests need `TEST_DATABASE_URL='postgres://rtyop:123456@127.0.0.1:5432/rwby?sslmode=disable'` (container `rwbyadv3-dev-pg`).
- Rulebooks: `task rules`, and `task rules-update` for intended golden diffs; mention the golden diff in the commit body.
- Never copy the module import path from displayed tool output (it is redacted); derive it with `go list -m`.
- `git add` only the task's files; never `commit -a`. Work happens on branch `feat/dust-buffs`.

## Review Focus

- Double click on Buff (two concurrent applies with the same expected count): exactly one buff and one spend. Tested in Task 2.
- A card listed on the market, at auction or in an open trade: refused before any Dust is taken. Tested in Task 2.
- An active run saved before the deploy resumes on the same floor (version 1, no mine). Tested in Task 7.
- A run that took the crystal then is knocked out or abandoned: 0 Dust, Liens and boxes still halved. Tested in Task 8.
- The renamed column keeps every balance and the old admin command is gone. Tested in Task 1.

---

### Task 1: Rename gold stars to Dust

**Files:**
- Modify: `internal/models/models.go` (`Player.GoldStars` → `Dust`), `internal/models/migrations/schema.snapshot.json`
- Create: `internal/models/migrations/00027_rename_gold_stars_to_dust.up.sql`
- Modify: `internal/ledger/money.go`, `internal/ledger/kinds.go` (comments only), `internal/monitor/rollup.go`, `web/admin/monitoring/players.go` (SQL `gold_stars` → `dust`)
- Modify: `internal/commands/shop/{prices.go,shop.go}` (`CurrencyGoldStars` → `CurrencyDust`, copy), `internal/commands/admin/admin.go` (`give-gold-stars` → `give-dust`, `GiveGoldStars` → `GiveDust`), `internal/commands/general/profile/*`, `internal/commands/general/begin/begin.go`, `internal/notifications/playerLevelUp.go` (`Rewards.GoldStars` → `Dust`, DM copy)
- Modify: `web/activity/shop.go` (JSON `goldStars` → `dust`, currency string `"dust"`), `www/src/lib/activity/api.ts`, `www/src/lib/shop/Shop.svelte`
- Modify: `docs/index.md` (currency table, `/shop` row)
- Modify: every `*_test.go` and `testdata/*.golden` that names gold stars (see `grep -rni "gold.\?star" --include=*.go --include=*.golden --include=*.ts --include=*.svelte`)
- Test: `internal/models/migrate_db_test.go`

**Interfaces:**
- Produces: `models.Player.Dust int64` (column `dust`), field set `models.Players.Dust`; `shop.CurrencyDust`; Activity shop JSON field `dust` and currency `"dust"`.

- [ ] **Step 1: Write the failing test** `TestRenameGoldStarsKeepsBalances` in `migrate_db_test.go`, following the file's existing migration-test helpers: migrate to 00026, insert a player with `gold_stars = 7`, migrate up, assert `SELECT dust FROM players` is 7 and no `gold_stars` column exists.
- [ ] **Step 2: Run** it with `TEST_DATABASE_URL` set. Expected: FAIL.
- [ ] **Step 3: Rename the field** in `models.go`, then `task db-migrate name=rename_gold_stars_to_dust`. The generator writes a drop + add: **replace the SQL by hand** with `ALTER TABLE "players" RENAME COLUMN "gold_stars" TO "dust";` (keep the goose header). `task db-check` must pass.
- [ ] **Step 4: Rename through Go, SQL strings, copy, Activity JSON and Svelte.** Every player-facing "gold star(s)" becomes "Dust crystal(s)" (or "Dust" in tight labels) with ✨. Shop label: `**5** ✨ Dust`. Admin subcommand `give-dust`, description "Give Dust crystals to a player". Level-up DM line: `%d Dust crystal(s)`.
- [ ] **Step 5: Verify**: `grep -rniI "gold.\?star" --include=*.go --include=*.ts --include=*.svelte --include=*.golden --include=*.md internal web www/src docs/index.md` returns only migration 00004/00026 SQL. Run `go test -p 1 ./...` (with `TEST_DATABASE_URL`), `task rules-update` (copy diffs only), `npm run test -w www`, `npm run check -w www`, prettier on touched www files. Expected: all PASS.
- [ ] **Step 6: Commit** `refactor(dust): rename gold stars to dust crystals`.

### Task 2: Buff rules and Apply

**Files:**
- Create: `internal/buffs/rules.go`, `internal/buffs/apply.go`, `internal/buffs/rules_test.go`, `internal/buffs/testdata/rules.golden`, `internal/buffs/apply_db_test.go`
- Modify: `internal/ledger/kinds.go` (`SourceBuff`, `KindCardBuffed` + doc line)

**Interfaces:**
- Consumes: `models.Player.Dust` (Task 1), `ledger.SpendDust`, `ledger.WithCard`, `trades.CardInOpenTrade`.
- Produces:
  - `const MaxBuffs = 3`; `var Costs = [MaxBuffs]int64{3, 6, 10}`
  - `func Cost(buffs int) (price int64, ok bool)` — ok false when `buffs >= MaxBuffs` or negative
  - `var ErrCardUnavailable, ErrMaxBuffs, ErrStale, ErrNotEnoughDust error` with player-facing messages: "This card can't be buffed right now.", "This card is fully buffed.", "This card changed, look again before buffing.", "You don't have enough Dust crystals."
  - `type Result struct { Card *models.Card; Price int64; Dust int64 /* balance after */ }`
  - `func Apply(ctx context.Context, db *models.DB, playerID string, cardID uuid.UUID, expectedBuffs int) (*Result, error)`
  - `ledger.SourceBuff Source = "buff"`, `ledger.KindCardBuffed Kind = "card.buffed"` with keys `buffs_before`, `buffs_after`, `price`

- [ ] **Step 1: Write failing tests.** `rules_test.go`: `TestCost` (0→3, 1→6, 2→10, 3→ok false, -1→ok false) and `TestRulebook` pinning: constants, cost per step, total to max (19), the multipliers table for buffs 0..3 per stat (health/damage `3^(b/7)`, aura `3^(b/9)`, healing `3^(b/10)`, armor `3^(b/14)`, 2 decimals), and one sample card's `cards.ComputeStats` at level 50, IV 80, rarity 2, buffs 0..3. `apply_db_test.go` (pattern: `internal/upgrade/engine_db_test.go`): success (buffs 0→1, Dust 10→7, one `dust.change` -3 source buff and one `card.buffed` row), at cap → `ErrMaxBuffs` and Dust unchanged, short balance → `ErrNotEnoughDust`, `expectedBuffs` mismatch → `ErrStale`, card not `Available` → `ErrCardUnavailable`, card in open trade → `ErrCardUnavailable`, other owner → `ErrCardUnavailable`, two goroutines applying with the same `expectedBuffs` → exactly one success, Dust spent once.
- [ ] **Step 2: Run** `go test ./internal/buffs` (with `TEST_DATABASE_URL`). Expected: FAIL (package missing).
- [ ] **Step 3: Implement** `rules.go` and `apply.go`. `Apply` runs in `db.Tx`: lock the player row `ForUpdate`, lock the card row `ForUpdate`, check ownership + `Available` + open trade, then cap, then stale, then `SpendDust` (false → `ErrNotEnoughDust`), then `ant.Inc` buffs, then `ledger.Record` the `card.buffed` event. Ordering of checks matches the error list above.
- [ ] **Step 4: Run** `go test ./internal/buffs ./internal/ledger` then `task rules-update`. Expected: PASS; new golden only.
- [ ] **Step 5: Commit** `feat(buffs): buff rules and apply`.

### Task 3: `/buff` command and the `/info` button

**Files:**
- Create: `internal/commands/inventory/buff/buff.go`, `internal/commands/inventory/buff/buff_test.go`
- Modify: `internal/commands/inventory/info/info.go:102` (add a Buff button next to Upgrade), the command list where `upgrade.UpgradeCommand` is registered (find with `grep -rn UpgradeCommand internal`)

**Interfaces:**
- Consumes: `buffs.Cost`, `buffs.Apply`, errors (Task 2); `cardref.Find`/`Explain`; `ui.OwnsMenu`, `ui.Ephemeral`.
- Produces: `func BuffCommand(deps *deps.Deps) builder.Command`; `func ViewButtonID(cardID uuid.UUID) string` = `/buff-card/{id}/view`; confirm button route `/buff-card/{card_id}/apply/{expected}`.

- [ ] **Step 1: Write failing tests** for the pure render: `TestBuffEmbed` — `buffView(card, dust)` for a card at 1 buff with 10 Dust shows `♡ Rare +`, health/damage/aura before → after, `Buff (6 ✨)` enabled; at 3 buffs the button is disabled with "Fully buffed"; with 2 Dust it is disabled with "You need 4 more Dust crystals".
- [ ] **Step 2: Run** `go test ./internal/commands/inventory/buff`. Expected: FAIL.
- [ ] **Step 3: Implement.** `/buff card:<ref>` (Menu "Inventory", option description "Which card do you want to buff ? A number, or latest.") replies with the view; the Buff button on `/info` opens the same view (owner only). The confirm button carries the expected buff count; pressing it calls `Apply` and edits the message into the result ("Ruby Rose is now ♡ Rare ++", new stats, Dust left). Each `buffs` error maps to an ephemeral reply with its message. Only the invoker can press (`ui.OwnsMenu`).
- [ ] **Step 4: Run** `go test -p 1 ./internal/commands/...` and `go vet ./internal/commands/...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(buffs): /buff command and info button`.

### Task 4: Dust every 10 levels

**Files:**
- Modify: `internal/notifications/playerLevelUp.go:89-99`, `internal/notifications/rules_test.go`, `internal/notifications/testdata/rules.golden`

- [ ] **Step 1: Write the failing test** `TestEveryTenLevelsPaysDust`: with `stats` seeded so no chance roll passes, `rollRewards(20, 19, now).Dust == 1` and `rollRewards(19, 18, now).Dust == 0`; `rollRewards(30, 0, now).Dust >= 3`.
- [ ] **Step 2: Run** `go test ./internal/notifications -run EveryTenLevels`. Expected: FAIL.
- [ ] **Step 3: Implement**: in the every-10-levels branch, `rewards.Dust++` unconditionally, then the existing 17.5% roll adds one more. Add the rule to the golden (`"dust every 10 levels"`).
- [ ] **Step 4: Run** `go test ./internal/notifications` and `task rules-update`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(dust): one dust crystal every ten levels`.

### Task 5: Activity buff endpoint and Dust token

**Files:**
- Modify: `web/activity/upgrade.go` (state gains buff fields; new route), `web/activity/upgrade_test.go`
- Modify: `design/core/css/tokens.css` (Dust tokens), and the design docs page that lists tokens if one exists (`grep -rn "ra-torch" design/docs`)

**Interfaces:**
- Consumes: `buffs.*` (Task 2).
- Produces:
  - `upgradeState` gains `Buffs int json:"buffs"`, `MaxBuffs int json:"maxBuffs"`, `BuffCost *int64 json:"buffCost"` (nil at cap), `Dust int64 json:"dust"`, `StatsBuffed *activityStats json:"statsBuffed"` (nil at cap: the stats with one more buff).
  - `POST /apis/activity/upgrade/{card}/buff` body `{ "expectedBuffs": int }` → `upgradeState` after the buff. Errors use the same huma error shape as `upgradeStart`, with the `buffs` messages.
  - Tokens: `--ra-dust-dim: #3FA7B8; --ra-dust: #7FE3F0; --ra-dust-bright: #C8F7FF; --ra-dust-glow: 0 0 16px 3px rgb(127 227 240 / 45%);`

- [ ] **Step 1: Write failing tests** in `upgrade_test.go` (follow its fake/DB pattern): state of a 1-buff card with 10 Dust has `buffs 1, maxBuffs 3, buffCost 6, dust 10` and `statsBuffed` health above `statsNow`; at 3 buffs `buffCost` and `statsBuffed` are null; POST buff with `expectedBuffs 1` returns buffs 2 and dust 4; POST with a stale count answers 409 with "This card changed, look again before buffing."; short balance answers 400 with the Dust message.
- [ ] **Step 2: Run** `go test ./web/activity -run Buff`. Expected: FAIL.
- [ ] **Step 3: Implement** the fields, the route and the error mapping; add the tokens.
- [ ] **Step 4: Run** `go test -p 1 ./web/...` and `npm run test -w design/core` if that workspace has token tests. Expected: PASS.
- [ ] **Step 5: Commit** `feat(buffs): activity buff endpoint and dust tokens`.

### Task 6: Forge Dust panel and ✨ on cards

**Files:**
- Create: `www/src/lib/forge/DustPanel.svelte`, `www/src/lib/forge/dust.ts`, `www/src/lib/forge/dust.test.ts`
- Modify: `www/src/lib/forge/api.ts` (`ForgeState` fields, `buff(cardId, expectedBuffs)`), `www/src/lib/forge/Forge.svelte` (mount the panel under the EV controls), `www/src/routes/activity/forge-preview/+page.svelte` (scenes), the Activity card list / detail components that show `EV +N` (`grep -rn "EV +" www/src/lib`)

**Interfaces:**
- Consumes: Task 5 JSON.
- Produces: `dust.ts`: `pips(buffs: number, max: number): boolean[]`, `buffLabel(state): { text: string; disabled: boolean }` → `"Buff (6 ✨)"` / `"Fully buffed"` (disabled) / `"Need 4 more ✨"` (disabled).

- [ ] **Step 1: Write failing tests** in `dust.test.ts` for `pips(1, 3) == [true, false, false]` and the three `buffLabel` cases.
- [ ] **Step 2: Run** `npm run test -w www -- dust`. Expected: FAIL.
- [ ] **Step 3: Implement** `dust.ts`, `DustPanel.svelte` (pips as ✨ lit/dim using `--ra-dust` tokens, stats now → buffed, price, player Dust, Buff button; on success a shimmer on the card and the new pip lit, with the existing forge success sound; under `prefers-reduced-motion` no shimmer and no sound, pip still lights), wire it into `Forge.svelte`, and show `· ✨N` after EV wherever cards list EV, only when buffs > 0. Preview scenes: `buff` (1 buff, 10 Dust), `buffshort` (1 buff, 2 Dust), `buffmax` (3 buffs); the preview's fake server answers the POST.
- [ ] **Step 4: Verify**: `npm run test -w www`, `npm run check -w www`, `npx prettier --write` touched files, `npm run lint -w www`. Render `forge-preview?scene=buff|buffshort|buffmax` on `npm run dev -w www -- --host 0.0.0.0 --port 5199 --strictPort`, screenshot each, press Buff in `buff` and screenshot the result. Expected: checks PASS; screenshots show the panel in all three states.
- [ ] **Step 5: Commit** `feat(forge): dust panel to buff cards`.

### Task 7: Dust mine floors

**Files:**
- Modify: `internal/dungeons/rooms.go` (`RoleDust`, legend gains `*`, validation), `internal/dungeons/floor.go` (versioned generator), `internal/dungeons/rules_test.go`, `internal/dungeons/floor_test.go`, `internal/dungeons/rooms_test.go`, `internal/dungeons/testdata/rules.golden`
- Create: `internal/dungeons/rooms/dust-mine-1.txt`
- Modify: `internal/models/models.go` (`Dungeon.FloorVersion int`), migration `00028_add_dungeon_floor_version.up.sql` (generated; existing rows must get 1: `ADD COLUMN ... NOT NULL DEFAULT 1` then `DROP DEFAULT`), `schema.snapshot.json`
- Modify: `internal/live/hub.go:423,453` (new runs store `dungeons.FloorVersion`; restore uses `run.FloorVersion`), wherever the dungeon row is inserted (`grep -rn "Dungeons.Insert\|models.Dungeon{" internal`)

**Interfaces:**
- Produces:
  - `RoleDust Role = "dust"`; `legend = "#.P~^dgGfB$CAo*"`
  - `const FloorVersion = 2`; `const DustRoomChance = 0.10`; `const dustSeed int64` (any fixed odd constant)
  - `func Generate(seed int64) *Floor` unchanged (version 1); `func GenerateVersion(seed int64, version int) *Floor` = `Generate` plus, when `version >= 2`, the mine pass
  - `Floor.Dust int` (room index, -1 when none)
  - `models.Dungeon.FloorVersion int` (column `floor_version`)

- [ ] **Step 1: Write failing tests.** `rooms_test.go`: a `dust` template with zero or two `*` is rejected; one with no Grimm spawn is rejected. `floor_test.go`: `TestGenerateUnchanged` — for seeds 1..500, `GenerateVersion(s, 1)` deep-equals `Generate(s)`, and `GenerateVersion(s, 2)` equals it except at most one room whose Role is `dust` and whose `Seed` and `Pos` are unchanged; `TestDustRoomPlacement` — any dust room has exactly one door, is not start/boss/treasure/ambrosius/secret; `TestDustRoomRate` — over seeds 1..10000 the share of version 2 floors with a mine is within 0.08..0.12.
- [ ] **Step 2: Run** `go test ./internal/dungeons`. Expected: FAIL.
- [ ] **Step 3: Implement.** Template `dust-mine-1.txt` (`roles: dust`, `difficulty: 3`): crystal veins drawn with `d` decoration around a central `*`, 3 to 5 Grimm spawns (`g`/`G`/`f`). Mine pass, after per-room seeds: `rng := rand.New(rand.NewSource(seed ^ dustSeed))`; if `rng.Float64() < DustRoomChance`, collect fight rooms with one door (not index 0, not boss), pick one with `rng`, set `Role = RoleDust`, `Template` from `RoomsFor(RoleDust)` with `rng`, keep `Seed`; set `f.Dust`. Live: `spawnRoomEnemies` and every place that treats fight rooms as locking/spawning (`grep -n RoleFight internal/live`) also treats `RoleDust` so. Golden: legend, the template, a seed with a mine drawn in full, the mine rate over 2000 seeds.
- [ ] **Step 4: Migration + hub**: add the field, `task db-migrate name=add_dungeon_floor_version`, fix the SQL default to 1, `task db-check`. New runs write `FloorVersion: dungeons.FloorVersion`; resume calls `GenerateVersion(run.Seed, run.FloorVersion)`. Practice runs use `FloorVersion`.
- [ ] **Step 5: Run** `go test -p 1 ./internal/dungeons ./internal/live ./internal/models` (with `TEST_DATABASE_URL`) and `task rules-update`. Expected: PASS; the existing "Floors of seeds 1..5" section is unchanged in the golden diff.
- [ ] **Step 6: Commit** `feat(dungeons): rare dust mine room`.

### Task 8: Dust crystal loot and payout

**Files:**
- Modify: `internal/live/run_loot.go` (`kindDust`, `*` marker), `internal/live/run_loot_test.go`
- Modify: `internal/dungeons/payout.go` (`Reward.Dust`), `internal/dungeons/payout_test.go`, `internal/dungeons/run_db.go` (credit), `internal/dungeons/run_db_test.go`, `internal/dungeons/abandon_db_test.go`, `internal/dungeons/result.go` (message), `internal/dungeons/rules_test.go`
- Modify: `internal/live/hub.go` (`dungeonEndMessage` gains `"dust"`)

**Interfaces:**
- Produces: pickup kind `"dust"` (`kindDust` in live, `pickupKindDust` in dungeons), id `r<room>-d`; `dungeons.Reward.Dust int64`; end message field `dust` (int).

- [ ] **Step 1: Write failing tests.** `run_loot_test.go`: a dust room's loot has one pickup with id `r<i>-d`, kind `dust`, amount 1 or 2, deterministic per seed; over 2000 room seeds the share of amount 2 is within 0.20..0.30. `payout_test.go`: taken `{liens 301, dust 2}` → won: `Dust 2`; lost: `Dust 0`, Liens 150. `run_db_test.go`: finishing a won run with a taken dust pickup credits Dust (balance +2, a `dust.change` row with source `dungeon`); a knocked-out run credits nothing. `abandon_db_test.go`: an idle-abandoned run with a taken crystal credits 0 Dust. `result.go` test (pure helper if needed): won message includes `2 ✨ Dust`, lost message with a taken crystal includes `the Dust crystal was lost`.
- [ ] **Step 2: Run** `go test -p 1 ./internal/live ./internal/dungeons` (with `TEST_DATABASE_URL`). Expected: FAIL.
- [ ] **Step 3: Implement.** `case '*':` in `roomLoot` draws the amount from the room rng (after the existing draws in marker order, so other loot of the room does not shift). `Payout` sums `dust` into `Reward.Dust` and zeroes it when `!won`. `finishActiveTx` calls `ledger.Dust(ctx, tx, playerID, r.Dust, ledger.SourceDungeon, ledger.WithRef(run.ID.String()))` when `r.Dust > 0`. The result line appends `, N ✨ Dust` on a win; on a loss with a crystal taken it appends `; the Dust crystal was lost`. `dungeonEndMessage` sends `dust` (the reward's, or for practice the taken total). Golden payout section gains the dust lines.
- [ ] **Step 4: Run** the same tests and `task rules-update`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(dungeons): dust crystals pay out on a won run`.

### Task 9: Dungeon client: crystal, mine, minimap, end screen

**Files:**
- Modify: `www/src/lib/dungeon/drawRoom.ts` (crystal pickup, veins for `d` in a dust room), `www/src/lib/dungeon/minimap.ts` (`dust` icon), `www/src/lib/dungeon/Dungeon.svelte` (pickup label `✨ N`, HUD loot, end screen line), `www/src/lib/dungeon/types.ts` (`Loot.dust`, `DungeonEnd.dust`, `MapRoom` role `dust`)
- Create: `www/src/routes/activity/dungeon-preview/+page.svelte` (dev-only, like the other `*preview*` routes: draws a dust mine room with its crystal, the minimap with a seen mine, and the end screen won/lost with a crystal), `www/src/lib/dungeon/loot.test.ts` if no test file covers the HUD loot helpers

- [ ] **Step 1: Write failing tests** for the pure helpers the change touches: the pickup label for `{k:'dust', n:2}` is `✨ 2`; the HUD loot accumulator adds dust; the end screen lines include `✨ 2 Dust` when won and `Dust crystal lost` when lost with dust taken.
- [ ] **Step 2: Run** `npm run test -w www`. Expected: FAIL.
- [ ] **Step 3: Implement** with `--ra-dust*` tokens read the way `drawRoom.ts` reads its palette today; the crystal gets a slow glint that stops under `prefers-reduced-motion`. The preview route is dev-only (guarded like the existing preview routes).
- [ ] **Step 4: Verify**: `npm run test -w www`, `npm run check -w www`, prettier, lint; render `/activity/dungeon-preview` on the dev server and screenshot it. Expected: PASS; the crystal, veins and minimap icon are visible.
- [ ] **Step 5: Commit** `feat(dungeons): draw dust mines and crystals`.

### Task 10: Monitoring

**Files:**
- Modify: `www/src/lib/admin/api.ts` (source list gains `buff`), `www/src/lib/admin/events.ts` + `events.test.ts` (`card.buffed` line), the dungeon/economy monitoring page and its API (`grep -rn "dungeon" web/admin/monitoring www/src/routes/admin/monitoring`) for mines found and crystals taken

- [ ] **Step 1: Write failing tests**: `events.test.ts` renders `card.buffed` with `buffs_before 1, buffs_after 2, price 6` as a readable line; the Go admin handler test returns `minesFound` and `crystalsTaken` counts for seeded runs (taken pickups of kind `dust`).
- [ ] **Step 2: Run** `npm run test -w www` and `go test ./web/admin/...`. Expected: FAIL.
- [ ] **Step 3: Implement**; `buff` gets a stable chart color through the existing stable color mapping.
- [ ] **Step 4: Run** both suites, `npm run check -w www`, prettier. Expected: PASS.
- [ ] **Step 5: Commit** `feat(monitor): dust buffs and mines`.

# Loot Box Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the six v2 box types with three tiers (plus set and card boxes), pick cards by scarcity with fading newness and seasonal variants, add rarity floors, then move opening into the Discord Activity with a reveal and a grid flip.

**Architecture:** Step 1 (Tasks 1–6) reworks `internal/cards`, `internal/lootbox` and `internal/models` and keeps the Discord `/open` buttons. A new `lootbox.Open` service does the transactional opening. Step 2 (Tasks 7–10) adds a box intent, a huma REST API in `web/boxes` (same shape as `web/trades`), switches `/open` to `LaunchActivity()`, and adds a `boxes` view to the Svelte Activity.

**Tech Stack:** Go 1.26, ant (ORM) + goose migrations, disgo, huma v2, SvelteKit 2 / Svelte 5 runes, vitest, `@rwby/design-core`.

**Spec:** `docs/superpowers/specs/2026-12-14-lootbox-redesign-design.md`: read it before any task.

## Global Constraints

- Box tiers are exactly `classic`, `rare`, `special` (`models.LootBoxType`). A set box is `special` + `set_id`. A card box is `special` + `card_type_id`.
- Scarcity weights: `1→8, 2→6, 3→4, 4→3, 5→2`. Missing scarcity = 3.
- Newness: from `released`, +2 scarcity for 14 days (day 0 to day 13), then +1 for 7 days (day 14 to day 20), then +0. Capped at 5.
- Season windows (inclusive, by month/day, any year): summer & summer-v2 Jul 1–Aug 31; halloween & halloween-v2 Oct 15–Nov 5; xmas Dec 10–Jan 6; cny Jan 20–Feb 20; valentines-day Feb 7–Feb 21; easter Mar 25–Apr 25. birthday, and any kind not in the table, are never in season.
- Rarity floors (clamp, never re-roll): classic none (0), rare Uncommon (1), special Rare (2). Dice: classic `stats.NormalLootDie`/`NormalLootExp`, rare `RareLootDie`/`RareLootExp`, special `LimitedLootDie`/`LimitedLootExp`.
- Bulk opens (count > 1) take only classic and rare boxes, classic first, oldest first.
- Every roll is on the server and seedable through `stats.Seed`. Iterate cards in **sorted ID order**, never in map order, so goldens are deterministic.
- Gameplay changes go through the rulebook. Run `task rules`. If a diff is intended, run `task rules-update` and say which golden changed in the commit message.
- Go tests: `export GOTMPDIR=$HOME/.cache/gotmp GOFLAGS=-p=2 GOMAXPROCS=4`. Never run `go clean -cache` or delete caches. DB tests need `TEST_DATABASE_URL`, a fresh database each time.
- `internal/*` packages never import `web/*`.
- Commits: conventional style (`feat(lootbox): …`), no Co-Authored-By or other trailers.

## Review Focus

1. **Backpack fills mid-batch.** Open all with 19 boxes and 5 free slots must open exactly 5, leave 14 unopened and report `Left: 14`. → test in Task 4.
2. **Double click or two tabs on the same box.** Two concurrent opens of the last classic box must not produce two cards. → test in Task 4.
3. **Card box for a card id that no longer exists, and set box for a category that was renamed away.** Both fall back to an any-card pick on the special tier and do not panic. → test in Task 2.
4. **Out-of-season variant in a tier box.** On 2026-03-01 no `*/summer` card may come out of a classic box in 20,000 seeded opens, while a set box for a set containing Ruby still yields `ruby/summer`. → golden in Task 2.
5. **Old rows after the migration.** A `classic_grimm` / `rare_grimm` / `limited` row must open as classic / rare / special, and a dungeon run snapshot with a `box:classic_grimm` pickup must pay classic. → tests in Task 3.

---

## Step 1: backend rework (Discord `/open` stays)

### Task 1: Card scarcity, release date and season kind

**Files:**
- Modify: `internal/cards/parser.go` (Card struct, `doVariants`)
- Modify: `internal/cards/validate.go`
- Create: `internal/cards/scarcity.go`
- Test: `internal/cards/scarcity_test.go`, `internal/cards/testdata/valid/` (add one card with variants using the new fields)

**Interfaces:**
- Produces:
  - `Card.Scarcity int` (`yaml:"scarcity"`; 0 means unset)
  - `Card.Released string` (`yaml:"released"`, `YYYY-MM-DD`)
  - `func (c *Card) BaseScarcity() int`: returns 3 when `Scarcity == 0`
  - `func (c *Card) ReleasedAt() (time.Time, bool)`: UTC midnight
  - `func (c *Card) SeasonKind() string`: the part of `ID` after the last `/`, `""` for a base card
  - `func (c *Card) Base() *Card`: `Parent` or the card itself

- [ ] **Step 1: Write failing tests** in `scarcity_test.go`:
  - `TestScarcityInheritance`: load `testdata/valid`. The test card `scarcetest` has `scarcity: 5` and variants `scarcetest/summer` (no scarcity) and `scarcetest/xmas` (`scarcity: 2`, `released: 2026-12-20`). Assert `BaseScarcity()` is 5, 5 and 2. Assert `scarcetest/summer` has no release date (it does not inherit the parent's `released` when the parent has none). Assert `SeasonKind()` is `""`, `"summer"` and `"xmas"`, and that `Base().ID == "scarcetest"` for all three.
  - `TestScarcityDefault`: a card without the field has `BaseScarcity() == 3`.
  - `TestValidateScarcity`: `validate` rejects `Scarcity: 6`, `Scarcity: -1` and `Released: "2026-13-01"`.
- [ ] **Step 2: Run them.** `go test ./internal/cards/ -run 'Scarcity' -v`. Expected: FAIL (fields undefined).
- [ ] **Step 3: Implement.** Add the fields and methods. In `doVariants`, a variant takes the parent's `Scarcity` and `Released` unless it sets its own (same rule as `Team`). In `validate`, scarcity must be in 0..5, and `Released` must be empty or parse with `time.Parse("2006-01-02", …)`.
- [ ] **Step 4: Run** `go test ./internal/cards/... && task rules`. Expected: PASS, no golden diff (no real card has the fields yet).
- [ ] **Step 5: Commit** `feat(cards): scarcity, release date and season kind`.

### Task 2: Weighted pick, newness, seasons and rarity floors

**Files:**
- Create: `internal/lootbox/scarcity.go` (weights + newness)
- Create: `internal/lootbox/seasons.go` (season table + `InSeason`)
- Create: `internal/lootbox/pick.go` (two-step pick)
- Rewrite: `internal/lootbox/lootbox.go`, `internal/lootbox/utils.go` (tiers + floors). Delete `internal/lootbox/options.go`.
- Modify: `internal/commands/boxes/open/open.go` (call the new API in place of `boxOf(...).PickFrom`)
- Rewrite: `internal/commands/boxes/open/rules_test.go` → move to `internal/lootbox/rules_test.go` with `testdata/rules.golden`
- Test: `internal/lootbox/lootbox_test.go` (replace), `internal/lootbox/pick_test.go`

**Interfaces:**
- Consumes: Task 1 methods.
- Produces:
  - `func EffectiveScarcity(c *cards.Card, now time.Time) int`
  - `func Weight(scarcity int) int`
  - `func InSeason(kind string, now time.Time) bool`
  - `func Pick(cs map[string]*cards.Card, setID string, now time.Time) *cards.Card`: `setID == ""` means any card. A set with no matching card falls back to any card.
  - `type Tier struct { IVDie, RarityDie stats.Dice; Floor int }`. Vars `Classic`, `Rare`, `Special`.
  - `func TierOf(t models.LootBoxType) Tier`: `rare`, `rare_grimm` → Rare; `special`, `limited` → Special; anything else → Classic (old names still compile until Task 3)
  - `func Roll(t Tier, card *cards.Card) *models.Card`: level-1 inventory card with IV and the clamped rarity, as the old `roll` built it
  - `func OpenBox(box *models.LootBox, cs map[string]*cards.Card, now time.Time) *models.Card`: card box → that card if it exists, else `Pick` with the box's set (nil = any). Then `Roll` with `TierOf(box.Type)`.

The pick algorithm (spec §"Which card"):
```
families := cards grouped by Base(), only bases with ≥1 eligible member, sorted by base ID
eligible member, setID == "": base card, or a variant with InSeason(SeasonKind, now)
eligible member, setID != "": any family member whose Categories contain setID (season ignored)
step 1: pick a family with weight Weight(EffectiveScarcity(base, now))
step 2: pick a member of it with weight Weight(EffectiveScarcity(member, now)), members sorted by ID
weighted draw: n := stats.RandN(0, total); walk the cumulative weights
```

- [ ] **Step 1: Write failing tests** in `pick_test.go`. Use a hand-built map, not the real cards:
  - `TestEffectiveScarcity`: released 2026-12-01, base 3. On Dec 1 → 5, Dec 14 → 5, Dec 15 → 4, Dec 21 → 4, Dec 22 → 3. Base 4 on Dec 1 → 5 (cap). No release date → base.
  - `TestInSeason`: `("xmas", 2026-01-06)` true, `("xmas", 2026-01-07)` false, `("summer", 2026-07-01)` true, `("birthday", any)` false, `("brand-new-kind", any)` false.
  - `TestPickWeights`: two families with no variants, scarcity 1 and 5. `stats.Seed(1)`, 40,000 picks. The scarcity-1 share is 0.80 ± 0.01 (8 / (8 + 2)).
  - `TestPickFamilyNotVariantCount`: family A has a base and 4 in-season variants, family B is a base only, both scarcity 3. In 40,000 picks each family is 0.50 ± 0.01.
  - `TestPickSeasonal`: family with `x` and `x/summer`. On 2026-03-01 a tier pick never returns `x/summer`. On 2026-07-15 it does. A set pick (`x` has category `S`) on 2026-03-01 returns `x/summer` sometimes.
  - `TestPickSetFallback`: `Pick(cs, "no-such-set", now)` returns a non-nil card.
  - `TestOpenBoxCardFallback`: a box with `CardTypeID` `"gone"` returns a card and does not panic. A box with `CardTypeID` `"x"` returns `x`.
  - `TestFloors`: `stats.Seed(1)`, 20,000 `Roll(Rare, c)` give no rarity 0, and 20,000 `Roll(Special, c)` give no rarity < 2.
- [ ] **Step 2: Run them.** `go test ./internal/lootbox/ -v`. Expected: FAIL.
- [ ] **Step 3: Implement** the files above. Delete the old `Lootbox` type, options, `PickCard`/`PickFrom`, the possibility cache and the package vars. In `open.go`, replace the `boxOf(...).PickFrom(currentLootbox, cards.Cards)` call with `lootbox.OpenBox(currentLootbox, cards.Cards, time.Now())` and delete `boxOf`.
- [ ] **Step 4: Write `TestRulebook`** in `internal/lootbox/rules_test.go`. Load `../../cards/yml` and pin `now := 2026-03-01` and `2026-07-15`. Sections:
  - per tier (Classic, Rare, Special), 20,000 seeded rolls: rarity % per tier and IV mean/min/max
  - pick share per scarcity step (all real cards, 20,000 picks)
  - the number of seasonal variants seen in 20,000 classic picks on each date
  - for one real set (`Team RWBY`), the share of out-of-season variants in 20,000 set picks on 2026-03-01
  - `EffectiveScarcity` of a fake card released 2026-02-15, on 2026-03-01 (day 14 → +1) and 2026-03-08 (day 21 → +0)
  
  Delete `internal/commands/boxes/open/rules_test.go` and its `testdata/rules.golden`.
- [ ] **Step 5: Run** `go test ./internal/lootbox/ -run TestRulebook -update`, then `task rules`, `go build ./...` and `go test ./internal/lootbox/... ./internal/commands/...`. Expected: PASS. Check the new golden by hand: the rare tier has 0% Common, the special tier has 0% Common and Uncommon, and Legendary/Collector match the spec table (0.16/0.06 for rare, 0.38/0.12 for special) to ±0.05.
- [ ] **Step 6: Commit** `feat(lootbox): weighted pick, fading newness, seasons, rarity floors`. Mention the new `internal/lootbox/testdata/rules.golden` in the message.

### Task 3: Three tiers, set boxes and the migration

**Files:**
- Modify: `internal/models/enums.go` (drop `LootBoxClassicGrimm`, `LootBoxRareGrimm`, `LootBoxLimited`. `LootBoxTypes()` returns classic, rare, special. `Label()` returns `string(t)`)
- Modify: `internal/models/models.go` (`LootBox.SetID *string`, with a comment like the one on `CardTypeID`)
- Create: `internal/models/migrations/00017_loot_box_tiers.up.sql`, generated, then hand-edited
- Modify: `internal/lootbox/utils.go` (`TierOf` loses the old names), `internal/lootbox/grant.go`
- Modify the remaining old-type sites:
  - `internal/arenas/loot.go` (grant classic)
  - `internal/live/run_loot.go`: drop `kindBoxGrimm`. A chest's Grimm count adds to the classic pickup, so one classic pickup carries both counts.
  - `internal/dungeons/payout.go`: `"box:classic_grimm"` still maps, now to `LootBoxClassic`, for runs saved before this change
  - `internal/dungeons/result.go` (`boxList` over classic and rare)
  - `internal/commands/general/begin/begin.go` (starter box classic)
  - `internal/commands/general/profile/embed.go` (classic, rare, special lines)
  - `internal/commands/shop/prices.go` and `shop.go`: delete `ItemGrimmBoxes` and `ItemRareGrimmBox` everywhere, including the choices and embed lines
  - `internal/commands/admin/admin.go` and `boxtypes.go`: types Classic, Rare, Special. `card` is optional on special only. New optional `set` string option with autocomplete over set names. `card` and `set` together → "Pick a card or a set, not both."
  - `internal/commands/preprod/command.go` (it already loops over `LootBoxTypes()`; check that it compiles)
- Test: `internal/lootbox/grant_db_test.go`, `internal/dungeons/payout_test.go`, `internal/models/migrate_db_test.go` (or the package's existing DB test file)

**Interfaces:**
- Produces:
  - `models.LootBox.SetID *string`
  - `func lootbox.Sets(cs map[string]*cards.Card) map[string]int`: set name → number of **families** with at least one member in it
  - `var lootbox.ErrSetTooSmall = errors.New("a set box needs a set of at least 2 characters")`
  - `func lootbox.GrantSpecial(ctx context.Context, tx *models.DB, playerID, cardTypeID, setID string, cs map[string]*cards.Card) error`: replaces `GrantLimited`. Empty strings mean unset. Returns `ErrSetTooSmall` when `Sets(cs)[setID] < 2`.

- [ ] **Step 1: Write failing tests:**
  - `TestGrantSpecialSet` (DB): granting `Team RWBY` inserts a special row with `SetID` set. A one-family set returns `ErrSetTooSmall` and inserts nothing.
  - `TestPayoutLegacyGrimmKind`: `Payout([]DungeonPickup{{Kind: "box:classic_grimm", Amount: 2, Taken: true}}, true)` → `Boxes[LootBoxClassic] == 3` (2 + the win bonus). Match the field names in `models.DungeonPickup`.
  - `TestMigrationRemapsBoxes` (DB): insert raw rows typed `classic_grimm`, `rare_grimm` and `limited` (with `card_type_id`) through SQL with goose down to 16, then migrate up. Expect `classic`, `rare` and `special` with the card kept. If the migration helper can't stop at a version, apply the hand-written UPDATE statements to rows inserted after the full migration instead, and note that in the test comment.
- [ ] **Step 2: Run** them. Expected: FAIL / compile errors.
- [ ] **Step 3: Implement** the model change, then `go run ./cmd/migrate diff loot_box_tiers`. Rename the generated file to `00017_loot_box_tiers.up.sql` if needed. Hand-edit it: keep the generated `ALTER TABLE "loot_boxes" ADD COLUMN "set_id" text;` and add
  ```sql
  UPDATE "loot_boxes" SET "type" = 'classic' WHERE "type" = 'classic_grimm';
  UPDATE "loot_boxes" SET "type" = 'rare'    WHERE "type" = 'rare_grimm';
  UPDATE "loot_boxes" SET "type" = 'special' WHERE "type" = 'limited';
  ```
  with a header comment that says why (spec, "Box model"). Then fix every compile error in the files listed above.
- [ ] **Step 4: Run** `go build ./... && go vet ./... && task db-check && task rules`. Golden diffs are expected in `models`, `shop`, `dungeons`, `live` (dungeon replay: Grimm pickups merged into classic) and `begin`. Read each diff: the only change must be Grimm/limited → classic/rare/special and removed shop items. Then run `task rules-update` and `go test ./...` (with `TEST_DATABASE_URL`).
- [ ] **Step 5: Commit** `feat(lootbox): three tiers, set boxes, migrate old box types`. List the changed goldens.

### Task 4: `lootbox.Open` service and the Discord `/open` buttons

**Files:**
- Create: `internal/lootbox/open.go`
- Modify: `internal/commands/boxes/open/open.go`, `embed.go`
- Test: `internal/lootbox/open_db_test.go`, `internal/commands/boxes/open/embed_test.go`

**Interfaces:**
- Consumes: `OpenBox`, `models.LootBox.SetID`.
- Produces:
  ```go
  // Kind names a shelf row: "classic", "rare", "special" (no set, no card),
  // "set:<set id>", or "card" (special boxes tied to a card). "" with Count > 1 is a bulk open.
  type Kind string
  func KindOf(b *models.LootBox) Kind
  type OpenRequest struct {
      PlayerID     string
      Kind         Kind
      Count        int    // 1, 10, or -1 for all
      BackpackSize int    // deps.Config.App.BackpackSize
      Now          time.Time
  }
  type OpenResult struct {
      Cards []*models.Card // in opening order
      Left  int            // boxes requested but not opened because the backpack is full
  }
  var ErrNoBox = errors.New("no box of this kind")
  var ErrNoSlots = errors.New("no available slots in the backpack")
  func Open(ctx context.Context, db *models.DB, req OpenRequest) (*OpenResult, error)
  ```
  `Open` runs one transaction, following today's `open.go`. It locks the player row (`ForUpdate`), counts free slots (`MaxSlots(BackpackSize) - count - BackpackReservedSlots`) and selects the boxes. For Count 1, that's the oldest box of `Kind`. For a bulk open, classic then rare, oldest first, limited to `min(Count, free)` (all = free). It deletes them by ID, checks the delete count equals the number selected (else `ErrNoBox`), rolls each with `OpenBox(box, cards.Cards, Now)`, inserts the cards with consecutive `Position` values and sets the selected card if none. With no box: `ErrNoBox`. With no free slot: `ErrNoSlots`. `Left` = boxes of the bulk set − opened.

- [ ] **Step 1: Write failing DB tests** in `open_db_test.go`:
  - `TestOpenOne`: one rare box → one card with rarity ≥ 1. The box row is gone.
  - `TestOpenKindSet`: a `set:Team RWBY` box → the card's family has category `Team RWBY`.
  - `TestOpenBulkSkipsSpecial`: 3 classic, 2 rare and 1 special box, Count -1 → 5 cards. The special box remains.
  - `TestOpenBulkStopsAtSlots`: 19 classic boxes, 5 free slots → 5 cards, `Left == 14`, 14 rows left.
  - `TestOpenNoSlots` → `ErrNoSlots`. `TestOpenNoBox` → `ErrNoBox`.
  - `TestOpenConcurrent`: one classic box, two goroutines `Open` Count 1 → exactly one succeeds and the other gets `ErrNoBox`. One card in total.
  - `TestOpenSelectsFirstCard`: a player with no selected card has the opened card selected.
- [ ] **Step 2: Run** with `TEST_DATABASE_URL` set. Expected: FAIL.
- [ ] **Step 3: Implement `Open`.**
- [ ] **Step 4: Rewrite `/open`** to call `lootbox.Open` with Count 1:
  - Buttons: classic, rare and special, plus one per `set:<id>` the player holds (label `"<n> <set> boxes"`), plus `card` when held. Component id `/open/{player_id}/{kind}`, with the kind path-escaped (`url.PathEscape`, since set names have spaces and apostrophes). Unescape in the handler.
  - Map `ErrNoBox` / `ErrNoSlots` to today's two messages.
  - The public card embed stays as it is. That is the step-1 "announcement".
  - `embed_test.go`: `generator` for a player holding 2 classic and 1 `set:White Fang` gives 4 buttons, and the White Fang button's custom id round-trips through the unescape.
- [ ] **Step 5: Run** `go build ./... && go test ./internal/lootbox/... ./internal/commands/boxes/... && task rules`.
- [ ] **Step 6: Commit** `feat(lootbox): transactional Open service behind /open`.

### Task 5: Level-25 reward uses the weighted pick

**Files:**
- Modify: `internal/notifications/playerLevelUp.go` (`randomCardTypeID` → `lootbox.Pick(cards.Cards, "", now).ID`)
- Test: `internal/notifications/rules_test.go` (golden diff expected)

Do **not** fix the `stats.HasChance` bug in this task (see the note at the end).

- [ ] **Step 1:** Make `rollRewards` take `now time.Time` and use `lootbox.Pick`. The worker passes `time.Now()`. Update the test call sites.
- [ ] **Step 2: Run** `task rules`. Expected: a diff only where special-box card ids are pinned. Then `task rules-update` and `go test ./internal/notifications/...`.
- [ ] **Step 3: Commit** `feat(notifications): level-25 special box uses weighted pick`.

### Task 6: Step 1 gate

- [ ] `go build ./... && go vet ./... && task db-check && task rules && go test ./...` with `TEST_DATABASE_URL` set on a fresh database. Expected: all PASS.
- [ ] `git log --oneline main..HEAD` shows Tasks 1–5. Stop here for owner review on preprod before Step 2.

---

## Step 2: the Activity

### Task 7: Box intent

**Files:**
- Modify: `internal/models/models.go` (new `BoxIntent` model + `DB.BoxIntents`, set up like `TradeIntent`)
- Create: `internal/models/migrations/00018_box_intents.up.sql` (generated with `go run ./cmd/migrate diff box_intents`)
- Create: `internal/lootbox/intent.go`
- Test: `internal/lootbox/intent_db_test.go`

**Interfaces:**
- Produces:
  ```go
  // models
  type BoxIntent struct { PlayerID string /* pk */; ChannelID string; Landed bool; CreatedAt time.Time }
  // lootbox
  const IntentLifetime = time.Hour
  func SetIntent(ctx context.Context, db *models.DB, playerID, channelID string, now time.Time) error // upsert, Landed=false
  func TakeLanding(ctx context.Context, db *models.DB, playerID string, now time.Time) (bool, error)  // true once per intent, sets Landed
  func AnnounceChannel(ctx context.Context, db *models.DB, playerID string, now time.Time) (string, error) // "" if none or expired
  ```
  The row is not deleted on landing: the channel stays readable for announcements until `IntentLifetime`.

- [ ] **Step 1: Write failing tests:**
  - `TakeLanding` returns true once, then false.
  - `AnnounceChannel` returns the channel after landing, and `""` at `now + 61m`.
  - A second `SetIntent` resets `Landed`.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement** (model, migration, funcs). **Step 4: Run** `task db-check && go test ./internal/lootbox/...` → PASS.
- [ ] **Step 5: Commit** `feat(lootbox): box intent for Activity landing and announcements`.

### Task 8: REST API `web/boxes` and announcements

**Files:**
- Create: `web/boxes/handler.go`, `web/boxes/shelf.go`, `web/boxes/open.go`
- Modify: `web/routes.go` (`boxes.NewBoxesHandler(w.deps, w.API, "/apis/boxes")` next to trades)
- Modify: `web/auth/discord/redirects.go` (+ `RedirectBoxes = "boxes"`) and the `handler.go` switch, following `RedirectTrades`
- Test: `web/boxes/handler_test.go` (use the same test guard injection as `web/trades`' `register(g, requireAuth)`)

**Interfaces:**
- Consumes: `lootbox.Open`, `lootbox.KindOf`, `TakeLanding`, `AnnounceChannel`, `EffectiveScarcity`, `cards.Cards`.
- Produces (JSON, wrapped in `api.OK` like trades):
  ```go
  type ShelfRow struct { Kind string `json:"kind"`; Tier string `json:"tier"`; Label string `json:"label"`; Count int `json:"count"` }
  type Banner struct { CardType string `json:"cardType"`; Name string `json:"name"` }
  type Shelf struct { Rows []ShelfRow `json:"rows"`; BulkCount int `json:"bulkCount"`; FreeSlots int `json:"freeSlots"`; Banners []Banner `json:"banners"` }
  type OpenBody struct { Kind string `json:"kind"`; Count int `json:"count" enum:"1,10,-1"` }
  type OpenedCard struct { ID string `json:"id"`; CardType string `json:"cardType"`; Name string `json:"name"`; Rarity int `json:"rarity"`; IV float64 `json:"iv"` }
  type Opened struct { Cards []OpenedCard `json:"cards"`; Left int `json:"left"` }
  // GET  /apis/boxes         → Shelf   (rows ordered classic, rare, special, set:* by name, card; zero-count rows omitted)
  // GET  /apis/boxes/intent  → { "land": bool }
  // POST /apis/boxes/open    → Opened  (ErrNoBox → 409 "You don't have any more of these loot boxes", ErrNoSlots → 409 "Your backpack is full")
  type Announcer interface { Announce(ctx context.Context, channelID, text string) error }
  ```
  `Banners`: base cards and variants whose `EffectiveScarcity(c, now) > c.BaseScarcity()`, sorted by name. `BulkCount` = classic + rare count. After a successful open, for each card with `Rarity >= 4`, `AnnounceChannel` → if non-empty, `Announcer.Announce` with `"<username> pulled a <tier name> <card name>!"` (tier name: `models.Card` rarity name, ♧ Legendary / ☆ Collector). This happens outside the transaction, and an announcement error is logged, never returned. The production `Announcer` wraps `deps.Client.Rest.CreateMessage`.

- [ ] **Step 1: Write failing handler tests** (fake guard and fake announcer, DB-backed):
  - The shelf for 2 classic, 1 rare and 1 `set:White Fang` box gives 3 rows, `bulkCount` 3, and the correct `freeSlots`.
  - Open `{kind:"", count:-1}` returns 3 cards, sorted by nothing (the client sorts).
  - Open with an unknown kind returns 409.
  - `TestPullAnnouncements` (pure): `pullAnnouncements("Yang", []*models.Card{r0, r4, r5})` returns 2 lines, the first `"Yang pulled a ♧ Legendary <name>!"`.
  - The handler holds `open func(context.Context, *models.DB, lootbox.OpenRequest) (*lootbox.OpenResult, error)` (production: `lootbox.Open`). With a fake that returns one rarity-5 card and an intent set for channel `"c1"`, the fake announcer is called once with `"c1"`. With no intent, it is not called. With an announcer that errors, the response is still 200.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** `go test ./web/...` → PASS.
- [ ] **Step 5: Commit** `feat(web): boxes API with shelf, open and pull announcements`.

### Task 9: `/open` launches the Activity

**Files:**
- Modify: `internal/commands/boxes/open/open.go` (the handler sets the intent with `event.Channel().ID().String()` and returns `event.LaunchActivity()`. Delete the button component, `HandleInteraction` and `embed.go`. In a DM — no guild — still launch, with `channelID = ""`, so nothing is announced)
- Test: `internal/commands/boxes/open/open_test.go` (if the command needs a disgo event, test the small `intentChannel(event)` helper instead)

- [ ] Steps: test → fail → implement → `go build ./... && go test ./internal/commands/...` → commit `feat(open): /open launches the Activity`.

### Task 10: The `boxes` Activity view

**Reference:** the approved mockup at
`/home/yewolf/workspace/rwbyadv3/.superpowers/brainstorm/1276642-1797272186/content/opening-flow-v2.html`. Open it in a browser. Its CSS keyframes (`shake`, `pop`, `flash`, `rays`, `cardin`, `flipin`, `wiggle`) and layout are the target look. Port them to Svelte using design-core tokens (`tierToken`, `--ra-canvas-*`, `--ra-font-display`) in place of the hard-coded hex values.

**Files:**
- Create: `www/src/lib/boxes/types.ts`, `api.ts` (same `get`/`post` helpers as `lib/trade/api.ts`, `BASE = '/apis/boxes'`), `order.ts` + `order.test.ts`
- Create: `www/src/lib/boxes/Boxes.svelte` (state machine: `shelf | reveal | batch`), `Shelf.svelte`, `Reveal.svelte`, `Batch.svelte`
- Modify: `www/src/routes/activity/+page.svelte`: `View` gets `'boxes'`. Add `landOnBoxes()` (calls `GET /apis/boxes/intent`), checked after `landOnTrade()` in both places that call it (including the no-selected-card path). Add a lobby button "Boxes" next to "Trades". `onLeave` returns to the lobby.

**Interfaces:**
- Consumes: Task 8 JSON.
- Produces (`order.ts`):
  ```ts
  export function sortByRarity(cards: OpenedCard[]): OpenedCard[]   // rarity desc, then IV desc; stable
  export function revealLength(rarity: number): 'short' | 'full'     // 0–1 short (~0.5 s), ≥2 full
  export function pauses(rarity: number): boolean                    // grid pauses on rarity ≥ 2
  ```

Behaviour (spec §"The boxes view"):
- **Shelf.** One row per `ShelfRow`, with a box in its tier color (classic = rarity 0 token, rare = rarity 2, special = rarity 3, set = rarity 4) and `×count`. Hovering wiggles the box and shows "Open 1 ›". Clicking it calls `open({kind, count:1})` → reveal. Buttons "Open 10" (disabled if `bulkCount` = 0) and "Open all (bulkCount)". Below: "Backpack · N free slots". A banner per `Banners` entry: "New: <name>, harder to pull for now".
- **Reveal.** Shake → flash in `rarityToColor(rarity)` → card (art `/cdn/cards/<cardType>/battle.png`, falling back to `getCardIconUri`) with name, `getCardRarityName` and `IV formatIv%`. `revealLength` picks the short or the full timeline. "Next box" opens another of the same kind (hidden when the row count reaches 0). "Skip animations" toggles a flag that persists for the session and jumps straight to the card. "Back" returns to the shelf.
- **Batch.** A grid of `sortByRarity(cards)`, sorted from the start. Cards flip in sequence (~180 ms apart), with an extra ~500 ms pause before any card where `pauses(rarity)` is true. Below: per-rarity counts, and if `left > 0`, "N boxes left: your backpack is full". Buttons "Back to shelf" and "Go to backpack" (link to the existing backpack page if the Activity has one; otherwise omit the button and note it in the commit).
- Errors from the API show as a toast via design-core's `Toaster` and leave the view on the shelf.

- [ ] **Step 1: Write `order.test.ts`**: `sortByRarity` on `[r0 iv10, r4 iv50, r2 iv90, r4 iv70]` → `[r4 iv70, r4 iv50, r2 iv90, r0 iv10]`. `revealLength(1) === 'short'`, `revealLength(2) === 'full'`. `pauses(1) === false`, `pauses(2) === true`.
- [ ] **Step 2: Run** `npm run test -w www` → FAIL. **Step 3: Implement** `order.ts` → PASS.
- [ ] **Step 4: Build the components** and wire them into `+page.svelte`.
- [ ] **Step 5: Run** `npm run check -w www && npm run lint -w www && npm run test -w www && npm run build -w www`. Expected: no errors.
- [ ] **Step 6: Run it for real.** Go and svelte-check do not catch broken animations. Start the bot in dev mode with a test player holding boxes. Open the Activity page in a plain browser (dev login), then take Playwright screenshots of the shelf, a reveal mid-animation (~1.3 s) and at the end, and a batch of 10 after all flips. Save them under the scratchpad, **do not commit them**, and list their paths in the report: the reviewer judges them, since the implementer may not be able to view images.
- [ ] **Step 7: Commit** `feat(www): boxes Activity view with reveal and grid flip`.

### Task 11: Step 2 gate

- [ ] `go build ./... && go vet ./... && task db-check && task rules && go test ./...` (fresh DB). Then `npm run check -w www && npm run test -w www && npm run build -w www`. Expected: all PASS.
- [ ] Manual on preprod: `/open` in a guild channel launches the Activity on the shelf. A forced Legendary (admin give-box special + preprod) posts in that channel. `/open` in a DM launches with no announcement.

---

## Notes for the owner, outside this plan

- `stats.HasChance(p)` returns `r.Float64() > p`, with `p` in percent (12.5) while the roll is in [0, 1). Level-up box, gold-star and backpack drops therefore **never** happen; the stats golden pins `HasChance(12.5) … 0`. This affects the box economy but belongs in a separate fix.
- The category cleanup (`"/"`, `Random`, one-card categories, `[Grimm, Classic]`, `[Grimm, Limited]`) and the `scarcity` values are owner data work. Until then every card is scarcity 3, and the one-card sets are refused as set boxes by `ErrSetTooSmall`.

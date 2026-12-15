# Badges and Veteran Welcome-Back Pack Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A badge system (code registry + `player_badges`), team-fan collection badges awarded wherever a player gains cards, and a one-time Veteran badge + welcome-back pack for v1 players imported straight into the database.

**Architecture:** New packages `internal/badges` (registry, award, collection check) and `internal/veterans` (claim, periodic job, import). Card-gaining paths call `badges.CheckCollections` inside their transaction and return newly earned badges; the Activity shows them on the box and trade summary screens. Veterans are claimed at `/begin` and by a River periodic job; a CLI imports the CSV a Python script extracts from the v1 dump.

**Tech Stack:** Go (disgo, ant ORM, goose migrations, River, huma), Svelte 5 (www), Python 3 (extraction script).

**Spec:** `docs/superpowers/specs/2026-12-14-badges-and-veterans-design.md`

## Global Constraints

- Never read, copy, print, log or commit `.superpowers/rwby202210291200.sql` or any real veterans CSV. Tests use synthetic data only.
- Badge IDs are stable strings, never renamed or reused.
- Badges are permanent: losing a card never removes one.
- A badge award failure never fails the action that triggered it (log it; the next ownership change retries).
- Welcome-back pack: 1 special set box, 5 rare boxes, 10 classic boxes, 10,000 Ⱡ, the `veteran` badge. Exactly once per Discord ID.
- Main teams for the set box: `Team RWBY`, `Team JNPR`, `Team STRQ`.
- Unclaimed `veterans` rows are deleted when `imported_at` is more than 1 year old (365 days). A claim clears `set_id` and `card_name`.
- No admin command or Discord attachment imports veterans.
- Every game rule gets a line in its package rulebook (`internal/rulebook`, `testdata/*.golden`); run `task rules`, and `task rules-update` only for intended diffs.
- Don't import `web/*` from `internal/*`.
- Commit messages: conventional (`feat(badges): …`), no `Co-Authored-By` or other trailers.

## Review Focus

1. A veteran who runs `/begin` while the periodic job claims the same row → exactly one pack (row lock `FOR UPDATE` + `claimed_at IS NULL` check in the same tx). Test in Task 6.
2. A trade gives both sides cards → both players get their collection check, not only the receiver. Test in Task 3.
3. Import run twice, or after some rows were claimed → no row reset, no second pack. Test in Task 8.
4. A badge row whose ID the registry no longer knows → skipped on `/profile` and `/badges`, no error. Test in Task 2.
5. A set with a family whose only cards are seasonal variants (e.g. `Team RWBY` cards with `Summer`) still counts that family once, via its base card. Test in Task 2.

---

### Task 1: Models and migration

**Files:**
- Modify: `internal/models/models.go` (new structs + `Configure`, register in the DB struct the way other models are)
- Create: `internal/models/migrations/00019_badges_and_veterans.up.sql` (generated)
- Modify: `internal/models/migrations/schema.snapshot.json` (generated)

**Interfaces:**
- Produces:
  - `models.PlayerBadge{PlayerID string; BadgeID string; EarnedAt time.Time}`, table `player_badges`, PK `(player_id, badge_id)`, FK `player_id → players.id` ON DELETE CASCADE; accessor `db.PlayerBadges`, field refs `models.PlayerBadges.PlayerID/BadgeID/EarnedAt`.
  - `models.Veteran{DiscordID string; SetID *string; CardName *string; ImportedAt time.Time; ClaimedAt *time.Time}`, table `veterans`, PK `discord_id`, `imported_at` default `now()`; accessor `db.Veterans`.

- [ ] **Step 1:** Add both structs following the existing model style (look at `PlayerCardFavorite` for a composite key and `Player` for `Configure`).
- [ ] **Step 2:** Run `go run ./cmd/migrate diff badges_and_veterans`. Rename the produced file to `00019_badges_and_veterans.up.sql` if needed; hand-check it has the PK, the cascade FK and `DEFAULT now()` on `imported_at` (add by hand if the generator omits it, with a comment).
- [ ] **Step 3:** Run `go run ./cmd/migrate check` → exit 0, and `go test ./internal/models/...` with `TEST_DATABASE_URL` set → PASS (`TestSchemaMatchesModels`).
- [ ] **Step 4:** Commit `feat(models): player badges and veterans tables`.

### Task 2: `internal/badges` registry, award, collections

**Files:**
- Create: `internal/badges/badges.go` (registry), `internal/badges/award.go`, `internal/badges/collections.go`
- Test: `internal/badges/rules_test.go`, `internal/badges/testdata/rules.golden`, `internal/badges/badges_db_test.go`

**Interfaces:**
- Consumes: Task 1 models; `cards.Card.Base()`, `cards.Card.Categories`, `cards.LoadCards`.
- Produces:
  ```go
  type Kind string
  const (Granted Kind = "granted"; Earned Kind = "earned")
  type Badge struct { ID, Name, Emoji, Description string; Kind Kind; Set string }
  func All() []Badge                       // registry order (table order in the spec)
  func Get(id string) (Badge, bool)
  func Award(ctx context.Context, tx *models.DB, playerID, badgeID string, now time.Time) (bool, error) // true if newly earned; INSERT … ON CONFLICT DO NOTHING
  func ForPlayer(ctx context.Context, db *models.DB, playerID string) ([]Earned, error) // registry order, unknown IDs skipped
  type Earned struct { Badge; EarnedAt time.Time }
  func CompletedSets(owned []string, cs map[string]*cards.Card) []string // owned = card type ids; returns set names fully covered
  func CheckCollections(ctx context.Context, tx *models.DB, playerID string, cs map[string]*cards.Card, now time.Time) ([]Badge, error) // newly earned only
  func CountEarnedKind(list []Earned) (earned, total int) // counts Kind==Earned only, total = registry earned count
  ```
- Registry values: exactly the spec's table (IDs `veteran`, `developer`, `team-rwby`, `team-jnpr`, `team-strq`, `team-cfvy`, `team-fnki`, `team-ndgo`, `team-sssn`; Sets `Team RWBY` … `Team SSSN`). Emojis: 🎖️ Veteran, 🛠️ Developer, 🌹 RWBY, 🛡️ JNPR, 🍂 STRQ, ☕ CFVY, 🎧 FNKI, 🌊 NDGO, 🐍 SSSN. Descriptions: "Played RWBY Adventures before v3.", "Builds RWBY Adventures.", "Has collected every member of Team RWBY." (same pattern per team).

- [ ] **Step 1: Failing tests.**
  - `TestRulebook` (golden over `../../cards/yml`): one line per badge (id, kind, name, set), and for each team set the family base ids it requires.
  - `TestCompletedSets`: `["ruby","weiss","yang"]` → no `Team RWBY`; adding `"blake"` → contains `Team RWBY`; a variant id of Ruby (pick one from the yml with `/`) instead of `ruby` still completes it.
  - DB tests: `TestAwardTwice` (second call returns false, one row); `TestCheckCollectionsAwardsOnce` (insert 4 RWBY cards → returns `[team-rwby]`, second call returns empty); `TestBadgesStayAfterCardLoss` (delete a card, `ForPlayer` still lists it); `TestForPlayerSkipsUnknown` (raw insert `badge_id='gone'` → not listed, no error).
- [ ] **Step 2:** `go test ./internal/badges/...` → FAIL (undefined).
- [ ] **Step 3:** Implement. `CheckCollections` loads the player's card type ids in one query, calls `CompletedSets`, awards each completed set's badge not yet held.
- [ ] **Step 4:** `go test ./internal/badges/... -run . -update` once for the golden, review it, then `go test ./internal/badges/...` → PASS.
- [ ] **Step 5:** Commit `feat(badges): registry, awards and team collection badges`.

### Task 3: Collection checks on every card-gaining path

**Files:**
- Modify: `internal/lootbox/open.go` (`OpenResult.NewBadges []badges.Badge`; call in `openTx` after cards are inserted, using `cards.Cards`, `req.Now`)
- Modify: `internal/trades/accept.go` (`swap` checks both players; `Accept` signature below)
- Modify: `web/trades/offers.go` (caller of `Accept`)
- Modify: `web/market/api/listings.go` (buyer, after the card moves)
- Modify: `internal/commands/market/auctions/end.go` (the new owner at lines ~159 and ~189)
- Tests: extend `internal/lootbox/open_db_test.go`, `internal/trades/actions_db_test.go`

**Interfaces:**
- Consumes: `badges.CheckCollections`.
- Produces:
  - `lootbox.OpenResult.NewBadges []badges.Badge`
  - `func (s *Service) Accept(ctx context.Context, tradeID uuid.UUID, playerID string) (*models.Trade, []badges.Badge, error)` — badges newly earned by `playerID` (the receiver). The initiator's are awarded silently.
- An error from `CheckCollections` is logged with `slog` and ignored (the action succeeds). Because it runs inside the tx, wrap it in a savepoint (`tx.Tx` nested, if ant supports it) or run it right after the tx commits in a new tx; pick whichever keeps the action's tx clean and say which in the commit message.

- [ ] **Step 1: Failing tests.** `TestOpenReportsNewBadge`: player owns ruby/weiss/yang, a card box for `blake` → `res.NewBadges` has `team-rwby`. `TestAcceptAwardsBothSides`: receiver completes RWBY with the offered card and the initiator completes JNPR with the requested one → `Accept` returns `[team-rwby]`, and the initiator holds `team-jnpr`.
- [ ] **Step 2:** Run them → FAIL.
- [ ] **Step 3:** Implement the five call sites. For market and auctions, award silently.
- [ ] **Step 4:** `go build ./... && go test ./internal/lootbox/... ./internal/trades/... ./web/... ./internal/commands/market/...` → PASS.
- [ ] **Step 5:** Commit `feat(badges): award team badges when cards change hands`.

### Task 4: `/profile`, `/badges`, `/admin give-badge`

**Files:**
- Modify: `internal/commands/general/profile/embed.go`, `profile.go` (load badges)
- Create: `internal/commands/general/badges/badges.go`, `embed.go`; register in `internal/commands/general/general.go`
- Modify: `internal/commands/admin/admin.go` (subcommand `give-badge`, options `user`, `badge` with choices = granted badges)
- Tests: `internal/commands/general/badges/embed_test.go`, admin test next to existing ones

**Interfaces:**
- Consumes: `badges.ForPlayer`, `badges.All`, `badges.CountEarnedKind`, `badges.Award`, `badges.Get`.
- Produces: `func badgeLine(list []badges.Earned) string` in profile (emojis joined by space, or `None yet`).

- [ ] **Step 1: Failing tests.** Profile field "Badges :" shows `🎖️ 🌹` for veteran+rwby, `None yet` for none. `/badges` embed: one field per earned badge (`emoji **Name**`, description + `<t:unix:d>`), title count `1 / 7` for veteran+rwby (granted not counted). `give-badge` with `team-rwby` → refused with a message; with `veteran` → row inserted.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement. `/badges` takes an optional `user` option, defaulting to the caller; a user without a player gets the usual "hasn't started" reply.
- [ ] **Step 4:** `go test ./internal/commands/...` → PASS.
- [ ] **Step 5:** Commit `feat(badges): profile field, /badges and admin grant`.

### Task 5: "New badge" line in the Activity

**Files:**
- Modify: `web/boxes/open.go` (`Opened.NewBadges []BadgeView` json `newBadges`), `web/trades/offers.go` + `web/trades/views.go` (`OfferView.NewBadges []BadgeView` json `newBadges,omitempty`, filled only by Accept)
- Create: `web/boxes/badge.go` or reuse one `BadgeView{ID, Name, Emoji string}` type (json `id`,`name`,`emoji`) in a small shared web package if both need it (no `web` import from `internal`).
- Modify: `www/src/lib/boxes/api.ts`, `Batch.svelte` (in `.after`, under `.summary`), `Reveal.svelte` (after the card is shown), `www/src/lib/trade/types.ts`, `Trades.svelte` (after a successful accept)
- Tests: `web/boxes/handler_test.go`, `web/trades/api_test.go`; www unit test if a helper is extracted

- [ ] **Step 1: Failing Go tests** asserting `newBadges` in the open and accept JSON.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement Go side → PASS.
- [ ] **Step 4:** www: line text `🏅 New badge: {emoji} {name}` per badge; in Batch it appears with the summary (same animation delay, never before the last flip).
- [ ] **Step 5:** `npm run check -w www && npm test -w www && npm run build -w www` → no errors.
- [ ] **Step 6:** Commit `feat(activity): show newly earned badges after opens and trades`.

### Task 6: `internal/veterans` claim and `/begin`

**Files:**
- Create: `internal/veterans/veterans.go`, `claim.go`
- Modify: `internal/commands/general/begin/begin.go`, `embed.go` (welcome-back message)
- Tests: `internal/veterans/claim_db_test.go`, `internal/veterans/rules_test.go` + golden, begin test

**Interfaces:**
- Consumes: `lootbox.GrantSpecial`, `badges.Award`, `cards.Cards`.
- Produces:
  ```go
  const (PackClassic = 10; PackRare = 5; PackLiens int64 = 10_000; ClaimWindow = 365 * 24 * time.Hour)
  var MainSets = []string{"Team RWBY", "Team JNPR", "Team STRQ"}
  type Claimed struct { SetID string; CardName string } // CardName "" when random
  func Claim(ctx context.Context, tx *models.DB, discordID string, cs map[string]*cards.Card, now time.Time) (*Claimed, error) // nil, nil when no row / already claimed / expired
  ```
- `Claim` steps exactly as the spec (lock row `FOR UPDATE`; treat a row older than `ClaimWindow` as absent).

- [ ] **Step 1: Failing tests.** Golden: pack constants and main sets. DB: `TestClaimGrantsPack` (1 special with set, 5 rare, 10 classic, +10,000 Ⱡ, `veteran` badge, `claimed_at` set, `set_id`/`card_name` NULL); `TestClaimTwice` (second returns nil, nothing more granted); `TestClaimNoRow`; `TestClaimExpired` (imported_at 366 days ago → nil); `TestClaimConcurrent` (two goroutines, each in its own tx → exactly one pack).
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement.
- [ ] **Step 4:** `/begin`: call `Claim` inside the creation tx after the starter rows; on a claim, add the welcome-back embed text: "Welcome back, hunter. You played RWBY Adventures before: here's a 🎖️ Veteran badge and a pack to start again." then the pack list, then "Your {CardName}'s been waiting for you: here's a {SetID} box." when CardName is set, else "Here's a {SetID} box.". Test it with a fake veteran row.
- [ ] **Step 5:** `go test ./internal/veterans/... ./internal/commands/general/...` → PASS; `task rules` → only the new golden.
- [ ] **Step 6:** Commit `feat(veterans): welcome-back pack claimed at /begin`.

### Task 7: Periodic job: claim for existing players, purge, backfill

**Files:**
- Create: `internal/veterans/job.go`, `internal/badges/backfill.go`
- Modify: `internal/app/cleanup.go` (`registerPeriodicJobs`)
- Tests: `internal/veterans/job_db_test.go`, `internal/badges/backfill_db_test.go`

**Interfaces:**
- Produces:
  - `type JobArgs struct{}`; `Kind() = "veterans"`; worker with `Work` that: (1) for each unclaimed, unexpired row whose `discord_id` has a player, runs `Claim` in its own tx and, on success, `notifications.DispatchDm(deps, player, <existing general category>, message)` with the same welcome text as `/begin`; (2) deletes unclaimed rows with `imported_at < now - ClaimWindow`. Returns counts for logging.
  - `type BackfillArgs struct{}`; `Kind() = "badges_backfill"`; runs `CheckCollections` for every player (batched).
  - Registered: `veterans` every 15 minutes (`RunOnStart: true`), `badges_backfill` on start only (a periodic job with a very long interval and `RunOnStart: true`, or a one-shot insert at startup with `UniqueOpts` — builder picks, say which).

- [ ] **Step 1: Failing tests.** `TestJobClaimsExistingPlayer`; `TestJobSkipsNoPlayer` (row stays, unclaimed); `TestJobPurgesExpired` (unclaimed 366-day-old row deleted, claimed old row kept); `TestBackfill` (player with full JNPR gets `team-jnpr`).
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement and register.
- [ ] **Step 4:** `go build ./... && go test ./internal/veterans/... ./internal/badges/... ./internal/app/...` → PASS.
- [ ] **Step 5:** Commit `feat(veterans): periodic claim and purge, badge backfill`.

### Task 8: `cmd/veterans import`

**Files:**
- Create: `cmd/veterans/main.go`, `internal/veterans/importer.go`
- Test: `internal/veterans/importer_db_test.go`

**Interfaces:**
- Produces: `func Import(ctx context.Context, db *models.DB, r io.Reader) (ImportCounts, error)`; `type ImportCounts struct{ Read, Inserted, Present int }`. CSV header `discord_id,set_id,card_name`; empty `card_name` → NULL. One tx, `ON CONFLICT (discord_id) DO NOTHING`. Rejects a row whose `set_id` is not in `MainSets` or whose `discord_id` isn't all digits (whole import fails, nothing written, error names the line number only, never the ID).
- CLI: `go run ./cmd/veterans import <csv>`; connects exactly like `cmd/bot/main.go` (`env.Load()`, same URL building), runs `models.Migrate` first? No: refuse if the `veterans` table is missing, never migrate prod from the CLI. Prints `read N, inserted N, already present N`.

- [ ] **Step 1: Failing tests.** `TestImportCounts` (3 rows → 3 inserted; again → 3 present); `TestImportKeepsClaim` (claimed row + re-import → `claimed_at` unchanged, `set_id` still NULL); `TestImportRejectsBadSet` (nothing written, error mentions "line 3").
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** PASS, `go vet ./cmd/veterans`.
- [ ] **Step 5:** Commit `feat(veterans): import CLI`.

### Task 9: Extraction script and git hygiene

**Files:**
- Create: `scripts/extract_veterans.py`, `scripts/test_extract_veterans.py`
- Modify: `.gitignore` (`veterans*.csv`, `.superpowers/*.sql`)

**Interfaces:**
- `python3 scripts/extract_veterans.py DUMP CARDS_DIR OUT_CSV`. Parses `COPY public.players (…)` and `COPY public.characters (…)` blocks by their column header (not positions). Per player who owns ≥1 character: top card = max by (`lvl`, `rarity`, `xp`); look up a v3 card whose `name:` equals the v1 `name` (case-insensitive, base cards and variants from `CARDS_DIR/**/*.yml`); if its categories contain a main team → that set + `card_name` = v1 name's first word (e.g. "Ruby"); else random main set (seeded by `random.Random(int(discord_id))` so reruns are stable) and empty `card_name`. Prints counts only.

- [ ] **Step 1: Failing tests** in `test_extract_veterans.py` with a synthetic dump string (3 players: Ruby lvl 90 on top → `Team RWBY,Ruby`; a non-team card on top → a main set, empty name, same result on rerun; a player with no characters → absent) and a tmp cards dir with two yml files.
- [ ] **Step 2:** `python3 -I -m pytest scripts/test_extract_veterans.py` → FAIL. **Step 3:** Implement (stdlib + PyYAML if already in `requirements.txt`, else a minimal `name:`/`categories:` line parser). **Step 4:** PASS.
- [ ] **Step 5:** `git check-ignore veterans.csv .superpowers/x.sql` → both ignored.
- [ ] **Step 6:** Commit `feat(scripts): extract the veteran list from the v1 dump`.

### Task 10: Whole-branch check

- [ ] `go build ./... && go vet ./...`
- [ ] `go test ./...` with `TEST_DATABASE_URL` on a fresh database → PASS
- [ ] `task rules` → PASS (goldens committed)
- [ ] `go run ./cmd/migrate check` → exit 0
- [ ] `npm run check -w www && npm test -w www && npm run build -w www`
- [ ] `git grep -nE '[0-9]{17,19}' -- ':!*.golden' ':!**/testdata/**'` shows no real Discord IDs added by this branch (synthetic test IDs only).

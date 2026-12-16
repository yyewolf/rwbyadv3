# Chat Box Drops Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans.
> Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Guild chat drops announced loot boxes, at most 3 per player per day.

**Architecture:** A new `internal/drops` package holds the odds, the capped
grant and the announcement. `internal/commands/events` throttles and calls it.
The server switch is one more guild toggle.

**Tech Stack:** Go, ant ORM, goose migrations, disgo.

**Spec:** `docs/superpowers/specs/2026-12-16-chat-box-drops-design.md`

## Global Constraints

- One roll per player per 30 s; guild messages only; needs `/begin`, no selected card.
- Drop 15 in 1000; rare 5 in 100, classic otherwise; 3 per day.
- Guild toggle key `box_drops`, label `Box drops`, default on.
- Announcement never pings; announcement channel when set, else the chat channel.
- Model changes get a migration (`task db-migrate name=...`); rules get goldens.

## Review Focus

- Two messages racing at 2 of 3 drops: one box only (row lock, Task 2).
- A player with no `player_limits` row: still drops, row created (Task 2).
- Existing `guild_settings` rows: drops on after migration (Task 1).
- Toggle turned off, then another toggle saved: stays off (Task 1).
- Bot cannot post in the channel: box kept, error logged (Task 2).

---

### Task 1: Storage, toggle and daily reset

**Files:** `internal/models/models.go`, new migration, `internal/settings/settings.go`,
`internal/commands/config/config.go`, `internal/app/cleanup.go`;
tests in `internal/settings/toggles_test.go`, `internal/drops/drops_db_test.go`.

**Produces:** `GuildSetting.BoxDropsEnabled bool`, `PlayerLimit.BoxDropsToday int`,
`settings.SettingBoxDrops = "box_drops"`.

- [ ] Failing tests: the `box_drops` toggle resolves, gets and sets the field, and is true on `DefaultGuildSetting`.
- [ ] Add the fields, toggle, `/config` choice; migration with `DEFAULT true` / `DEFAULT 0`; reset `BoxDropsToday` in `cleanupWorker`.
- [ ] `go test ./internal/settings/`, `go run ./cmd/migrate check`; commit.

### Task 2: `internal/drops`

**Files:** `internal/drops/{drops.go,drops_test.go,drops_db_test.go,rules_test.go,testdata/rules.golden}`.

**Produces:**
- `Roll(drop, rare int) (models.LootBoxType, bool)`: `drop` in [0,1000), `rare` in [0,100).
- `Grant(ctx, db *models.DB, playerID string, t models.LootBoxType) (bool, error)`: false at the cap; locks the limit row.
- `Announcement(playerID string, t models.LootBoxType, openMention string) discord.MessageCreate`.
- `MaybeDrop(ctx, d *deps.Deps, playerID, guildID, channelID string)`: toggle, roll, grant, post.

- [ ] Failing tests: `Roll(14,4)` rare, `Roll(14,5)` classic, `Roll(15,0)` none; three grants succeed and the fourth is refused with 3 boxes stored; concurrent grants never exceed 3; no limit row still grants; disabled guild gets nothing; announcement allows no mentions.
- [ ] Implement; write the golden with `-update`; run with `TEST_DATABASE_URL`; commit.

### Task 3: Hook into chat

**Files:** `internal/commands/events/events.go`, `events_test.go`, golden.

**Consumes:** `drops.MaybeDrop`.

- [ ] Failing test: the drop throttle lets one of two back-to-back calls through for a user, independently of the XP throttle.
- [ ] Add `dropRollInterval = 30 * time.Second`; after `LoadPlayer`, before the selected-card check, call `go drops.MaybeDrop(...)` for guild messages when the throttle passes.
- [ ] `go test ./...`, update golden; commit.

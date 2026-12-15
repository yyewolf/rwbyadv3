# Plan: roleplay commands, market announcements, Activity settings

Spec: `docs/superpowers/specs/2026-12-15-rp-announcements-activity-settings-design.md`.
Tasks run one after another on branch `worktree-feat-rp-announce-settings`. Each task
ends with one commit.

## Global constraints

- Go: `export GOTMPDIR=$HOME/.cache/gotmp GOFLAGS=-p=2 GOMAXPROCS=4` and prefix heavy
  commands with `nice -n 10`. Never run `go clean` or delete any cache.
- DB tests need `TEST_DATABASE_URL`; get a brand-new database for each run with
  `export TEST_DATABASE_URL=$(/tmp/claude-1000/s/095808278947/scratchpad/freshdb.sh)`.
- Every task's gate: `go build ./... && go vet ./... && task db-check && task rules &&
  go test ./...` (with `TEST_DATABASE_URL`). Tasks touching `www/` also need
  `npm test -w www && npm run check -w www && npm run build -w www`.
- `internal/*` never imports `web/*`.
- Every Discord message this branch sends sets allowed mentions to none
  (`discord.AllowedMentions{}` / the builder equivalent).
- Commits: conventional style, exactly the message given, no Co-Authored-By or any
  other trailer. Never git push/reset/checkout/rebase/stash. Never touch `cards/`.
- Keep the style of the files around you: tabs, short comments that say why.

## Task 1: `/rp` and `/roll` (#135)

- New package `internal/commands/roleplay` with `Commands(deps)` returning both
  commands, menu `"Roleplay"`; register it in `internal/commands/commands.go`
  (and add the menu wherever menus are listed for `/help`, if such a list exists).
- `/roll`: optional integer options `min` (default 1) and `max` (default 100).
  Pure function `rollBetween(rng, min, max) (int, error)` returning an error when
  min > max; uniform over [min, max] inclusive. Public reply
  "{display name} rolled **N** ({min}–{max})".
- `/rp`: required string `message` (max length 2000), optional string `card`
  with autocomplete over the player's own cards (name + level, value = card id;
  look at how other commands autocomplete cards, e.g. `/select` or trades, and
  reuse it), optional attachment `image`. Pure function choosing the card:
  explicit card id must belong to the player, else the selected card, else an
  error. Public embed: title "{card name} says:", description = message,
  thumbnail = the card's icon URL, colour = rarity colour (reuse the helpers the
  card embeds use), footer = user's display name and avatar, image = attachment
  URL when its content type starts with `image/`. Errors are ephemeral.
- Tests: table tests for `rollBetween` (bounds hit, min == max, min > max) and for
  the card choice (explicit own card, explicit foreign card, fallback to
  selected, none selected).
- Commit: `feat(roleplay): /rp and /roll`

## Task 2: shared settings toggles

- New package `internal/settings` exporting `Toggle[T]` (Key, Label, Get, Set),
  `PlayerToggles []Toggle[models.PlayerSetting]`, `GuildToggles
  []Toggle[models.GuildSetting]`, `PlayerToggle(key)` and `GuildToggle(key)`
  lookups. Same keys, labels and order as today in
  `internal/commands/general/settings/settings.go` and
  `internal/commands/config/toggles.go`. Keep the `Setting*` key constants
  (move them into `internal/settings`, alias or replace usages).
- Switch both commands to it and delete their local tables. Move/adapt
  `internal/commands/config/toggles_test.go` so the coverage stays.
- No behaviour change: existing tests and goldens pass untouched.
- Commit: `refactor(settings): share the player and guild toggles`

## Task 3: market announcements (#132)

- `models.Auction` gains `GuildID *string` (comment: the server the auction was
  started from, nil from a DM). Generate the migration with
  `task db-migrate name=add_auction_guild`; check `task db-check`.
- `/auctions add` (see `internal/commands/market/auctions/add.go`, the guild is
  known at the validation step) stores the guild id.
- New package `internal/announce` with
  `Market(ctx, deps, guildID *string, msg discord.MessageCreate)`: no-op for nil
  guild, guild setting with `MarketAnnouncements` off, or no channel; otherwise
  posts to `NotificationChannelID` with allowed mentions none. Errors are logged
  with slog and swallowed. Make the sender and setting lookup injectable so it
  can be unit-tested without Discord.
- Post when the auction is created ("{seller mention} put {card name} up for
  auction, ends <t:UNIX:R>") and when it ends with a winner in
  `auctionEndBidder` ("{card name} sold to {winner mention} for {amount}" — use
  the same currency wording as the existing auction DMs). Nothing for no-bid
  endings.
- Tests: announce no-op cases + posting case with a fake sender; a DB test that
  `/auctions add` persistence keeps the guild id if there is an existing DB test
  for auctions to extend, otherwise cover the model round-trip.
- Commit: `feat(market): announce auctions in the server they started from`

## Task 4: settings API for the Activity

- Discord lookups behind an interface in `internal/settings` (implemented with the
  bot REST client from deps, never imported from `web/*`):
  `CanManage(ctx, guildID, userID) (bool, error)` — owner, or @everyone/member
  roles grant Administrator or ManageGuild; `TextChannels(ctx, guildID)
  ([]Channel{ID, Name}, error)` — guild text channels sorted by position.
- Service in `internal/settings`: `ForPlayer`, `SetPlayer(key, enabled)`,
  `ForGuild(guildID, userID)` (canManage false → empty toggles/channels),
  `SetGuildToggle`, `SetGuildChannel` (channel must be one of TextChannels; log
  like `/config` with guild_id, setting, admin_id). Errors: `ErrUnknownSetting`,
  `ErrNotManager`, `ErrUnknownChannel`.
- Huma operations in `web/activity` (new file `settings.go`), registered in
  `NewHandler` with the same middlewares as `/me`:
  - `GET /apis/activity/settings?instance=` →
    `{player:{toggles:[{key,label,enabled}]}, guild: null | {canManage, channelId, channels:[{id,name}], toggles:[...]}}`
  - `PUT /apis/activity/settings/player` body `{key, enabled}` → player block
  - `PUT /apis/activity/settings/guild?instance=` body `{key?, enabled?, channelId?}` → guild block
  The guild comes only from the instance: reuse the same lookup as
  `live` store `GuildOf` (Discord instance API, instance must contain the player;
  dev mode accepts `dev-<guild>` and `dev` = no guild). Factor that lookup out so
  both use one function rather than copying it. Error codes: 400 `unknown_setting`
  / `unknown_channel`, 403 `not_manager` / `foreign_instance`.
- Tests with fakes: DM instance (guild null), non-manager (canManage false, PUT
  403), manager read + toggle + channel, foreign channel id, unknown key, owner
  without roles counts as manager, a role with Administrator counts.
- Commit: `feat(activity): settings API for players and server managers`

## Task 5: Settings view in the Activity

- `www/src/lib/settings/api.ts` (typed calls using `lib/request.ts`) and
  `www/src/lib/settings/Settings.svelte`.
- `routes/activity/+page.svelte`: add `'settings'` to `View`; render it before the
  `me.selectedCard` check (like trades and boxes); a "Settings" button in the
  lobby `.ctas` and on the "Select a card with /select first" box.
- Screen: heading "Settings"; section "You" with one switch per player toggle;
  section "This server" when `guild` is not null: when `canManage`, a channel
  `<select>` ("No channel" option disabled once one is set is fine) and one switch
  per guild toggle; otherwise the line "Only members with Manage Server can change
  this server's settings." A "Back" button returns to the lobby.
- Switches save on change, optimistic; on failure revert and show a short inline
  error. Switches are real `<input type="checkbox" role="switch">` with labels.
- Styling only with design system tokens (`--ra-*`), matching the existing
  `.box`/`.cta` look; must fit a 360 px wide Activity frame.
- Unit test (vitest) for the api/state helper: optimistic update + revert.
- Commit: `feat(activity): settings screen`

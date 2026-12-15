# Roleplay commands, market announcements, Activity settings

Date: 2026-12-15. Issues: #135 (`/rp`, `/roll`), #132 (announcement channel), and a
settings screen in the Activity. Built together on one branch because the settings
screen shows the market announcements switch that #132 makes real.

## Why

- #135: v2 parity. Players used `/rp` to speak as their character and `/roll` for
  dice during roleplay.
- #132: `/config channel` stores an announcement channel and `/config toggle` has
  a "Market announcements" switch, but only arena spawns post there; the market
  switch is saved and never read.
- Settings screen: `/settings` (player DM switches) and `/config` (server settings)
  only exist as slash commands. The Activity should offer the same settings on one
  screen.

## Goals

1. `/rp` and `/roll` slash commands.
2. Auctions announce in the server they were started from, when that server turned
   market announcements on and set a channel.
3. A Settings view in the Activity with a **You** section (DM switches) and a
   **This server** section (channel + toggles) that only Manage Server members can
   change.

## Non-goals

- Release notes, events or other new announcement kinds (later issues).
- Removing or changing `/settings` and `/config`: they stay, the screen is a second
  way in.
- New settings. The screen shows exactly what the commands have today.

## Anti-goals

- The page must never decide which server it is in or whether the member is an
  admin: both are resolved server-side on every request.
- No mass mentions: every message this branch posts sends with no allowed mentions.

## Approaches

**Toggle definitions.** (a) Copy the toggle tables from both commands into the
web API; (b) move them into one shared package used by the commands and the API.
Picked **(b)**: copies drift, and the screen and commands must agree on keys and
labels.

**Admin check.** (a) Trust a flag from the page; (b) Activity OAuth with the
`guilds.members.read` scope; (c) the bot looks up the member, the guild's roles and
owner over REST and computes Manage Server itself. Picked **(c)**: (a) is unsafe,
(b) means re-consent for every player and a new scope for one screen.

**Where the guild comes from.** Reuse the Activity instance lookup the arena
already uses (`live` store `GuildOf`: Discord's instance API, checked to contain
the player; dev mode accepts `dev-<guild>`). Never a guild id from the page.

## Design

### #135 Roleplay (`internal/commands/roleplay`, menu "Roleplay")

- `/rp message:<text, max 2000> [card:<one of your cards, autocomplete>] [image:<attachment>]`
  Defaults to the player's selected card. Replies publicly with an embed: title
  "{card name} says:", description = message, thumbnail = card icon, colour = the
  card's rarity colour (reuse whatever the card embeds already use), footer = the
  user's name and avatar, image = the attachment if it is an image. Ephemeral
  error when the player has no selected card and gave none, or picked a card that
  isn't theirs. No allowed mentions.
- `/roll [min=1] [max=100]`: integers; min > max is an ephemeral error. Replies
  "{user} rolled **N** (min–max)". Uses a uniform draw over [min, max] inclusive
  (v2's formula was off by one, don't port it).
- Unit tests for the roll bounds and the rp target choice.

### Shared settings (`internal/settings`)

- `PlayerToggles` (key, label, get, set on `models.PlayerSetting`) and
  `GuildToggles` (same on `models.GuildSetting`), with `PlayerToggle(key)` /
  `GuildToggle(key)` lookups. Keys stay exactly as today (`level_up`,
  `card_level_up`, `market`, `trades`, `missions`; `duels`,
  `market_announcements`, `arenas`) so stored component ids keep working.
- `/settings` and `/config` switch to it; behaviour unchanged, existing tests keep
  passing.

### #132 Market announcements

- `models.Auction` gains `GuildID *string` (nil when started in a DM) plus a
  migration (`task db-migrate name=add_auction_guild`).
- `/auctions add` records the guild it ran in.
- A small helper (`internal/announce`) posts a message to a guild's announcement
  channel if `MarketAnnouncements` is on and a channel is set; it logs and drops
  errors (missing channel, missing permission) instead of failing the auction.
- Posted: when an auction starts ("{seller} put {card} up for auction, ends
  <t:…:R>") and when it ends with a winner ("{card} sold to {winner} for {price}").
  Nothing for auctions with no bids. Mentions rendered but not pinged.
- Arena spawn posting stays as it is.

### Settings API (`web/activity`, behind the proxy check + session auth)

- `GET /apis/activity/settings?instance=<id>` →
  `{ player: { toggles: [{key,label,enabled}] }, guild: null | { canManage, channelId, channels: [{id,name}], toggles: [{key,label,enabled}] } }`.
  `guild` is null when the instance has no guild (DM). When `canManage` is false,
  `channels` and `toggles` are empty.
- `PUT /apis/activity/settings/player` `{key, enabled}` → updated player block.
- `PUT /apis/activity/settings/guild?instance=<id>` `{key, enabled}` or
  `{channelId}` → updated guild block. Re-resolves the guild and re-checks Manage
  Server every time; 403 `not_manager` otherwise. `channelId` must be one of the
  guild's text channels. Logs like `/config` (guild_id, setting, admin_id).
- Manage Server = guild owner, or any of the member's roles (and @everyone) grants
  Administrator or Manage Server. Done with bot REST calls (member, guild roles);
  a cache may be used if disgo already has it.
- Channels: the guild's text channels from bot REST, sorted by position.
- Handler tests with fakes for the Discord lookups: DM instance, non-manager,
  manager, foreign channel id, unknown key.

### Settings view (`www/src/lib/settings/Settings.svelte`)

- New `settings` view in `routes/activity/+page.svelte`, reachable from a
  "Settings" button in the lobby and on the "select a card first" box (the
  screen does not need a selected card).
- Layout: title, **You** section with one switch per DM toggle, **This server**
  section with the channel `<select>` and the server switches. Not a manager: one
  line "Only members with Manage Server can change this server's settings." DM:
  the section is hidden. "Back" returns to the lobby.
- Switches save on change, optimistic, revert and show a short error on failure.
- Styled with the design system tokens (`--ra-*`) like the other views.

## Left to the builder

- Exact embed wording and colours within the above.
- Whether the Discord permission lookup lives behind an interface in
  `internal/settings` or next to the instance client; keep `web/*` out of
  `internal/*`.

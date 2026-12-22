# Onboarding

## Problem

A new player's path had three leaks:

- `/begin` replied with three pages of prose and no button that did anything. Its docs link pointed at the retired github.io site.
- The Activity, opened before `/begin` (from `/play`, `/open` or Discord's Activity shelf), answered "Play the bot once first" and stopped.
- After the first box, nothing told the player what to do next, and nothing measured where they dropped off.

## Design

### One way to start

`internal/onboarding.Begin` creates a player: the starter rows, the ledger events, the veteran claim. `/begin` and the Activity both call it. It answers `ErrExists` for a user who already has a player, also when two starts race. The `player.joined` event records the door in `data.via`: `command` or `activity`.

### `/begin`

One embed: what the player starts with, three numbered first steps, the disclaimer. Buttons: Open your box (launches the Activity on boxes, `LaunchBoxes`) and Guide (`APP_BASE_URI/docs/start/`, hidden without a base). Anyone may press Open: someone without an account lands on the Activity's welcome. `/begin` run again answers ephemerally with Open the game. The old pager's custom ids still route and turn the message into the new welcome.

### The Activity welcome

`POST /apis/activity/token` for a Discord user with no player answers 404 `no_player` with the access token, so the page can finish the SDK handshake. The welcome screen shows Team RWBY, the three first steps and Begin your adventure. Begin posts the token to `POST /apis/activity/begin`, which reads the user from Discord, calls `onboarding.Begin` and answers a session plus the veteran welcome-back text. A veteran sees that text before moving on. Everyone else lands on the boxes screen, or on Home through the welcome's skip link (start and skip to Home), which creates the same account. Dev mode adds `POST /apis/activity/dev-begin {playerId}`: `?dev=<unknown id>` shows the welcome in a plain browser.

The first box open already selects the first card (`lootbox.Open`), so the player can fight once the box is open.

### Getting started on Home

`/me` carries `firstSteps {box, grimm, dungeon, mission}` for players younger than 14 days with a step left, null otherwise. Each step is read from what the player owns or played, so it ticks off wherever they did it. Home lists the four steps above everything else, with a button on the next one. Hide sets `players.first_steps_hidden` (`POST /apis/activity/first-steps/hide`), so the list stays hidden on every device. The steps pay no reward.

The empty Collection offers Open your boxes.

### Funnel

`GET /apis/admin/monitoring/onboarding?range=` counts the players created in the range: by door, and how many opened a box, fought a solo Grimm, ran a dungeon, sent an expedition and came back on a later day (`player_days`). The admin Onboarding page draws it as bars over the cohort.

## Not in this change

- Rewards for the first steps (an economy and rulebook change).
- A day-one nudge DM for players who began and never played.
- A member-join welcome: it needs the privileged GuildMembers intent.

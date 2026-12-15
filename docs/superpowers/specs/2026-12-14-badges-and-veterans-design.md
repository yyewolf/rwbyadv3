# Badges and the veteran welcome-back pack

Date: 2026-12-14 · Status: approved design, not yet planned

## Why

v3 launches as a fresh start: nothing carries over from v1 or v2. The owner
still wants to reward the players who come back. A local export of the v1
database (`.superpowers/rwby202210291200.sql`, 29 Oct 2022, git-excluded)
lists them: 4,657 players, 3,995 of whom own at least one card. Returning
players get a **Veteran** badge and a one-time **welcome-back pack**.

v3 has no badges at all, so this ships a real badge system that later
achievements and events reuse, not a one-off flag.

## Goals

- A badge system: a list of badges in code, a record of who earned what and
  when, shown on `/profile` and in a `/badges` command.
- Two kinds of badge: **granted** (by an admin or an import: Veteran,
  Developer) and **earned** (awarded by the game when a condition is met).
- First earned badges: the team-fan badges v1 and v2 had (collect every
  member of a team).
- Veterans get the Veteran badge and the welcome-back pack exactly once,
  whether they start v3 after the import or had already started before it.

## Non-goals

- Migrating anything else from v1/v2 (cards, liens, v1's earned badges: only
  118 players held any).
- Showing badges in the Discord Activity beyond the "new badge" line on
  the box and trade summary screens (no badge next to names, no badge
  page). It has no profile view today; that can come later.
- Stat badges (Rich boi, Crate opener, Dungeon master…). They need counters
  v3 doesn't keep yet; they come later on top of this system.
- Badges that do something (buffs, discounts). Badges are cosmetic.
- Announcing v3 to v1 players (DMs to people who haven't come back).

## Anti-goals

- **The v1 player list in git, in an image, in a log, or on Discord.** The
  repo is public and Discord IDs plus activity are personal data (GDPR). Only
  a stripped list (Discord ID, set, character name) leaves the owner's
  machine, and only straight into the prod database through a port-forward
  (owner's decision). No admin command or attachment carries it.
- Keeping v1-derived data longer than needed: unclaimed rows are deleted one
  year after import, and a claimed row keeps only what stops a second claim
  (owner's decision).
- Veteran status giving lasting gameplay power. The pack is a head start,
  granted once.
- A badge check on every command (v2's model). It grew more expensive with
  each badge.
- A veteran claiming the pack twice.

## Approaches considered

- **A. Registry in code, awarded where things happen. Picked.** Badges are a
  Go list; `player_badges` records awards. Earned badges are checked at the
  points where their condition can change. Fits how v3 defines box tiers and
  seasons in code and is easy to pin in goldens.
- **B. v2's model: run every badge's check after every command.** Least
  wiring, but cost grows with each badge and every command pays it.
- **C. Badges as data (yaml or editable rows).** Event badges without a
  deploy, but earned badges still need code for their condition: two systems.

## Design

### Badge registry

New package `internal/badges`. A badge:

| field | meaning |
|---|---|
| `ID` | stable string, stored in the database (`veteran`, `team-rwby`…). Never reused or renamed. |
| `Name` | shown to players ("Veteran", "RWBY Fan") |
| `Emoji` | shown before the name |
| `Description` | one line ("Played RWBY Adventures before v3.") |
| `Kind` | `granted` or `earned` |
| `Set` | for collection badges: the card category to complete |

Badges for this release:

| ID | Name | Kind | Condition |
|---|---|---|---|
| `veteran` | Veteran | granted | in the imported v1 list |
| `developer` | Developer | granted | admin grant |
| `team-rwby` | RWBY Fan | earned | owns a card of every family in `Team RWBY` |
| `team-jnpr` | JNPR Fan | earned | same, `Team JNPR` |
| `team-strq` | STRQ Fan | earned | same, `Team STRQ` |
| `team-cfvy` | CFVY Fan | earned | same, `Team CFVY` |
| `team-fnki` | FNKI Fan | earned | same, `Team FNKI` |
| `team-ndgo` | NDGO Fan | earned | same, `Team NDGO` |
| `team-sssn` | SSSN Fan | earned | same, `Team SSSN` |

The list matches v1/v2's team badges. A "family" is a base card and its
variants, as `lootbox.Sets` already counts them: any variant of Ruby counts
as Ruby.

Badges are **permanent**: losing a card (trade, sale, release) never removes
an earned badge.

### Storage

Next migration (`00019`), next to `00018_box_intents`:

- `player_badges (player_id, badge_id, earned_at)`, primary key
  `(player_id, badge_id)`, `player_id` referencing `players` with cascade
  delete. Awarding is `INSERT … ON CONFLICT DO NOTHING`, so awarding twice is
  harmless.
- `veterans (discord_id text PRIMARY KEY, set_id text NULL, card_name text
  NULL, imported_at timestamptz NOT NULL DEFAULT now(), claimed_at
  timestamptz NULL)`. No foreign key: most rows belong to people with no v3
  player yet. A claim clears `set_id` and `card_name`; only `discord_id`,
  `imported_at` and `claimed_at` stay.

A `badge_id` the registry no longer knows is skipped on display, not an error.

### Earned badges: when they are checked

`badges.CheckCollections(ctx, tx, playerID)` loads the player's card families
once and awards every collection badge they now meet. It runs in the same
transaction as every path that gives a player a card:

- opening boxes (`lootbox/open.go`),
- accepting a trade (`internal/trades`),
- buying on the market and winning an auction,
- any other path that inserts a card or moves `cards.player_id` to a player.

The builder lists the paths by searching for card inserts and owner updates;
each gets the call and a test.

Newly earned badges are returned so the caller can say so, as one line
("🏅 New badge: RWBY Fan") on:

- the box batch summary in the Activity: the boxes open API response gains a
  `new_badges` list (id, name, emoji) and the www summary screen shows it
  after the flips (owner's decision),
- the trade result screen in the Activity, the same way through the trades
  API,
- the Discord reply for market buys and auction wins. A failure to award never fails the action: the
badge is awarded on the next ownership change.

A one-off backfill runs at deploy (migration or startup job, builder's call)
for players who already completed a team.

### Display

- `/profile` gets a **Badges** field: the emojis of the player's badges, or
  "None yet".
- New `/badges [user]`: each earned badge with emoji, name, description and
  earned date, and a count of **earned** badges only ("4 / 7"). Granted
  badges are listed but don't count toward the total, since they can't be
  worked towards. Defaults to the caller; another user's badges are public
  like their profile.

### Admin

- `/admin give-badge user badge`: grants a granted-kind badge. Refuses earned
  badges (they come from play).
No admin command imports veterans (see Import below).

### Veteran claim

`veterans.Claim(ctx, tx, discordID)` in one transaction:

1. Load the `veterans` row; stop if missing or `claimed_at` is set (`SELECT …
   FOR UPDATE`).
2. Award the `veteran` badge.
3. Grant the pack:
   - 1 special box with `set_id` = the row's set (`lootbox.GrantSpecial`),
   - 5 rare boxes, 10 classic boxes,
   - 10,000 Ⱡ added to `players.liens`.
4. Set `claimed_at = now()` and clear `set_id` and `card_name`.

It runs:

- at **`/begin`**, inside the transaction that creates the player. The
  `/begin` reply adds a welcome-back message: "Welcome back, hunter. You
  played RWBY Adventures before: here's a Veteran badge and a pack to start
  again", listing the pack and the set box's team.
- in the **`veterans` periodic job** (River, next to the jobs in
  `internal/app/cleanup.go`, every 15 minutes), for unclaimed rows whose
  Discord ID has a v3 player: veterans who started v3 before the import.
  Each claim is its own transaction. They get a DM through the existing
  notifications path; if DMs are closed, the badge and the boxes are still
  there for `/profile` and `/open` to show.

The same job deletes unclaimed rows whose `imported_at` is more than one
year old. After that the pack can no longer be claimed.

The 10,000 Ⱡ and the pack contents are constants in the `veterans` package,
pinned in its golden.

### The set box's team

Each veteran's set is picked during extraction (below):

1. Take their v1 card with the highest level (ties: higher rarity, then more
   XP).
2. Map its v1 name to the v3 card of the same name. If that card's
   categories contain `Team RWBY`, `Team JNPR` or `Team STRQ`, use it.
3. Otherwise pick one of those three at random.

The claim message names the team, and when step 2 matched, the character:
"Your Ruby's been waiting for you: here's a Team RWBY box."

To show the character, the CSV gets a third column, `card_name` (empty when
the set was picked at random), stored in `veterans.card_name`.

### Extraction (owner's machine only)

`scripts/extract_veterans.py DUMP CARDS_DIR OUT_CSV`: reads the pg_dump text
`COPY` blocks (no Postgres needed) and the v3 card yaml, and writes
`discord_id,set_id,card_name` for every v1 player who owns at least one
character. Tests run against a small synthetic dump in the test file, never
the real one. `.gitignore` gets `veterans*.csv` and `*.sql` dumps under
`.superpowers/`.

### Import (owner's machine → prod database)

`go run ./cmd/veterans import CSV` connects with the same database settings
the bot reads (pointed at a `kubectl port-forward` of the prod Postgres) and
upserts every row in one transaction: `ON CONFLICT (discord_id) DO NOTHING`,
so running it twice changes nothing and never resets a claim. It prints
counts only (rows read, inserted, already present), never IDs. It does not
grant anything: the periodic job and `/begin` do. The CSV stays on the
owner's machine.

### Rulebook

New goldens, regenerated with `task rules-update` and reviewed:

- the registry: every badge, its kind and condition,
- collection checks: a player one family short, complete with variants
  only, complete then trading a card away (keeps the badge),
- the veteran claim: pack contents, liens, badge; a second claim grants
  nothing; a missing row grants nothing,
- extraction's set pick on synthetic players (team card on top, non-team
  card on top, ties).

## Left to the builder

- Emojis: Unicode placeholders (🎖️ Veteran, 🛠️ Developer, a team colour
  emoji per team) until the owner uploads application emojis.
- Where the backfill runs.
- The exact wording of the messages, in the bot's existing voice.
- Whether `/badges` is its own command or a `/profile badges` subcommand,
  following how sibling commands are grouped.

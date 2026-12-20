# Loot box redesign

Date: 2026-12-14 · Status: implemented on main.

## Why

Opening a box today is a Discord button that answers with a card embed. There's
no build-up and no reveal, and it doesn't feel exciting. The box model behind it is a
v2 leftover: six types, where the Grimm variants exist only because v2 could not
mix Grimm and characters in one box, and `special` and `limited` roll exactly
alike. Every pool entry is equally likely and each seasonal variant is its own
entry, so a character with many variants (Ruby has 5) is several times *more*
likely than a background Grimm. The tiers barely differ (Collector is 0.02 % in a classic
box against 0.06 % in a rare one).

The redesign makes opening an event in the Discord Activity and gives the box
tiers and the cards real meaning.

## Goals

- Seasonal variants (summer, xmas…) are a seasonal treat, not part of the all-year pool.
- Opening a box has a reveal: build-up, a rarity tell, then the card.
- Opening many boxes is quick and still fun (grid flip).
- One box family: tiers by quality, every box can roll characters or Grimm.
- Popular and new cards are rarer to pull; new cards' rarity fades over time.
- Higher tiers feel better, through a rarity floor, without inflating the top tiers.
- Set boxes: a box that only rolls cards from one set (team / faction).

## Non-goals

- Live spectating of someone else's reveal (possible later as a watch mode).
- A pity counter.
- Changing box sources (level-up, missions, dungeons, arenas, shop) beyond
  remapping the types they grant. Chat drops stay with issue #136.
- Rebalancing Legendary / Collector odds.

## Anti-goals

- Overpowered boxes: higher tiers must not noticeably raise Legendary or
  Collector rates.
- Rolling on the client: every roll happens on the server, the Activity only animates.
- A rollout that changes odds and UI at once without a chance to check the odds
  on preprod first.

## Approaches considered

- **A. REST view in the Activity, like trades. Picked.** Huma endpoints
  for the shelf and for opening. The server opens a batch in one transaction and
  returns the cards, and a `boxes` view in the Activity animates them. This is the
  least code for a request/response action and is easy to test. Spectators see a
  channel announcement, not the reveal.
- **B. Live hub mode, like duels.** A websocket room in `internal/live/hub.go`
  that the server drives, so the channel could watch pulls live. Rejected: a lot of
  code for a request/response action, and the hub is already large. It can be
  added later as a watch mode on top of A.
- **C. A better reveal inside Discord only.** Rejected: the owner chose the
  Activity.

## Design

### Box model

Three tiers: `classic`, `rare`, `special`. A box row can also carry:

- `card_type_id` (exists): the box yields exactly this card. Used by the
  level-25 reward.
- `set_id` (new column, text, nullable): the box only rolls cards whose
  `categories` contain this set. A **set box** is a special-tier box with a `set_id`.

Card filters no longer split characters and Grimm: every tier rolls any card.

Migration (next number after `00016`):

- `classic_grimm` → `classic`, `rare_grimm` → `rare`, `limited` → `special`.
  `limited` rows keep their `card_type_id`.
- Add `loot_boxes.set_id`.

Code that grants or names old types is remapped: `models/enums.go`
(`LootBoxTypes`, `Label`), `arenas/loot.go`, `live/run_loot.go`,
`dungeons/payout.go` + `result.go`, `commands/general/begin` (starter box
becomes a classic), `commands/admin` (`boxtypes.go`), `commands/general/profile/embed.go`,
`commands/shop` (drop `grimm_boxes` and `rare_grimm_box`, keep prices and the
10-classic→1-rare exchange), `lootbox/grant.go` (`GrantLimited` becomes a grant
for a set or a card on the special tier), `notifications/playerLevelUp.go`
(the level-25 reward picks its card with the new weighted, two-step pick,
newness and seasons included, instead of uniformly: Claude's call). In-progress dungeon runs
holding `box:classic_grimm` pickups map to classic. Their goldens are regenerated
with `task rules-update` and the diffs reviewed.

### Sets

A set is a value of a card's `categories`. The categories need cleanup before
they can serve as sets. The owner does this data work: `"/"`, `Random` and
one-card categories (`Zwei`, `Maiden`, `Headmasters`) get merged or renamed,
and the v2 box names leaked into Grimm (`[Grimm, Classic]`, `[Grimm, Limited]`)
are removed. The cleaned `categories` field stays the only source; no
separate `sets:` field.

*Builder's call:* granting a set box for a category with fewer than 2 cards is
refused (a one-card set box is a card box). Unlootable cards do not count.

### Which card: weights

New optional card yaml fields:

- `scarcity: 1..5`: 1 = background character, 5 = most popular. Missing means 3.
  The owner sets the values by hand, using the RWBY wiki (popularity). Claude
  can suggest starting values per card for the owner to correct.
- `released: YYYY-MM-DD`: release date of the card.
- `lootable: true|false`: missing means true. `false` takes the card or
  variant out of every pick (tier, set, and the level up special box pick):
  it can no longer be looted, but it stays fully defined, so owned copies
  render as before and an admin or event card box for it still yields it.

Variants inherit these fields from their parent unless they set them.

Newness fades: from `released`, the card gets **+2 scarcity** (capped at 5)
for 14 days, then +1 for 7 days, then nothing. Cards without `released` never
get a boost. The effective scarcity is computed at open time from the current
time, so there is no cron and no stored state.

Scarcity maps to a pick weight in one table, a starting point to tune:

| scarcity | 1 | 2 | 3 | 4 | 5 |
|---|---|---|---|---|---|
| weight | 8 | 6 | 4 | 3 | 2 |

**Picking happens in two steps (owner's decision).** Today each variant is its own pool
entry (105 base cards, about 195 entries; Team RWBY alone has 27), so a character's
chance grows with its variant count. The new pick:

1. **Pick a character** (a base card and its family) with probability
   weight / sum of weights over the characters that pass the box's filter.
   Scarcity and `released` are read from the base card. A variant's own
   `released` boosts only that variant, through the newness rule, in step 2.
2. **Pick a variant** of that character, uniformly, among the base card and the
   variants **eligible for this box** (below).

**Seasonal variants (owner's decision).** In general (tier) boxes, seasonal variants are only
eligible **during their season**. Outside it they drop only from set boxes,
card boxes and event grants. The season is the part of the variant id after `/`, and windows
live in one table in code. Proposed windows, which are Claude's call for the owner to tune:

| kind | window |
|---|---|
| summer, summer-v2 | Jul 1 – Aug 31 |
| halloween, halloween-v2 | Oct 15 – Nov 5 |
| xmas | Dec 10 – Jan 6 |
| cny | Jan 20 – Feb 20 |
| valentines-day | Feb 7 – Feb 21 |
| easter | Mar 25 – Apr 25 |
| birthday | never (event grants only) |

A variant kind missing from the table is never in season, so a new kind added
to the yaml does not leak into the general pool.

- **Set boxes** include every variant of the set's characters, in season or not.
  This is part of what makes them worth having.
- **Card boxes** yield exactly their card, variant id included.
- During its season a character's variants join step 2. The character's own
  chance in step 1 does not change.

Because the weight depends on time, the current "possibilities cached on first
pick" in `lootbox.Lootbox` goes away or is keyed on the time. The pick takes a
`now` so tests can pin it.

### Rarity and IV

Rarity (Common → Collector) and IV stay separate rolls with today's per-tier
dice (`stats.NormalLoot*`, `RareLoot*`, `LimitedLoot*` for classic, rare and special).
New: a **rarity floor** that clamps results below it up to it, so the higher
tiers stay unchanged:

| Tier | Floor | C | U | R | VR | L | Coll |
|---|---|---|---|---|---|---|---|
| classic | none | 81.4 | 15.1 | 2.8 | 0.55 | 0.09 | 0.02 |
| rare | Uncommon | 0 | 95.0 | 3.9 | 0.85 | 0.16 | 0.06 |
| special (incl. set) | Rare | 0 | 0 | 98.3 | 1.23 | 0.38 | 0.12 |

Clamping was picked over re-rolling: a re-roll would push Collector in a
rare box from 0.06 % to about 0.27 %.

### Rulebook

`commands/boxes/open` goldens (or the `lootbox` package's, wherever the logic
lands) pin, over seeded openings:

- rarity and IV distribution per tier (with the floors),
- pick rate per scarcity step (per character, then variant share),
- seasonal variants absent from tier boxes out of season and present in
  season (fixed dates), always present in set boxes,
- the newness boost at fixed dates (day 0, 15, 22),
- set boxes yielding only set cards,
- card boxes yielding the card, and a vanished card or set falling back to any card.

### Step 1: backend rework behind today's `/open`

Ships on its own so the odds and the migration can be checked on preprod first:

- everything above (model, migration, weights, newness, floors, remapped
  grants, shop),
- `/open` keeps its Discord buttons, now three tiers plus one button per set
  the player holds.

### Step 2: the Activity

**Discord.** `/open` sets an intent (the same mechanism as `trades.Service.SetIntent`)
and calls `LaunchActivity()`, and the Activity lands on the `boxes` view. The
old buttons go away.

**API** (huma, under the Activity auth like `web/trades`):

- `GET /apis/boxes`: the shelf: count per tier, set boxes grouped by set (with
  the set name), card boxes, free backpack slots, and running newness banners
  (cards currently boosted, with their name).
- `POST /apis/boxes/open {kind, count}`: `kind` is a tier, a set or a card box
  group, and `count` is 1, 10 or `all`. Count 10 and `all` take boxes from the whole
  shelf, worst tier first, and ignore `kind`. Opens at most the free slots, in one
  transaction (claim rows, lock the player, insert cards, set the selected
  card if none), the same way as today's `open.go`. Returns the cards with
  rarity and IV, and how many boxes were left unopened because the backpack is full.

**Bulk opens (Claude's call, owner OK'd).** Open 10 and Open all take only **classic and rare**
boxes, classic first. Special, set and card boxes open one at a time from
their own row. They are bought with gold stars or come from events, so a
bulk open must not burn through them. "Open all (n)" counts classic + rare only.

**Announcements (Claude's call).** A Legendary or Collector pull posts a bot message in the
channel where `/open` was run. The intent stores that channel ID. If there is no
intent (Activity launched another way, intent expired) or the context is a DM,
nothing is announced. The server never takes a channel ID from the client. In step 1,
Discord's `/open` announces in its own channel.

**The `boxes` view** (Svelte, in `www/src/lib/boxes/`, wired into
`routes/activity/+page.svelte` as a new `View`):

- *Shelf:* one row per tier, set and card box group, with box art in the tier color and a
  count. Clicking a row opens one box of that kind. Buttons **Open 10** and
  **Open all (n)**. Free slots shown. Newness banner when a boost is running.
- *Single reveal:* the box shakes (harder for better pulls), a flash in the
  rarity color, then the card flips in with rays. Commons play a short
  ~0.5 s version. "Next box" and "Skip animations" are always there.
- *Batch (Open 10 / Open all):* a grid flip. Cards flip in sequence and the grid
  pauses briefly on Rare or better. Results are **sorted by rarity by default**,
  with a per-rarity count and "Go to backpack".
- Colors and fonts come from `@rwby/design-core` tier tokens; card art comes from
  the existing card art.

The mockups the owner approved are at
`.superpowers/brainstorm/1276642-1797272186/content/opening-flow-v2.html`
(local, not committed).

## Left to the builder

- Package layout for the weight, newness and floor logic (inside `internal/lootbox`).
- Exact animation timings and easing.
- The intent's storage (reuse the trades intent or a small sibling).
- Error copy (backpack full, box gone).

# RWBY Adventures

RWBY Adventures is a Discord card game set in Remnant. You collect characters as cards, open
boxes, trade and sell on the market, send your cards on missions, explore dungeons, and duel other
players.

## Getting started

1. Add the bot to your server (`/invite` gives the link) or join a server that has it.
2. Run `/begin` to create your profile. You start with 500 Ⱡ (Liens, the game's currency).
3. Vote for the bot on top.gg, then run `/daily` for your first boxes. Do it every day: the
   streak improves the rewards.
4. Open your boxes with `/open`, look at your cards with `/inventory`, and pick the card you play
   with using `/select`.

## Currencies

| | How you get it | What it buys |
|---|---|---|
| **Liens (Ⱡ)** | level-ups, daily, missions, duels, selling cards | shop items, market listings and auctions |
| **Gold stars** | rare level-up reward | special boxes in the shop |

## Cards

Every card has a level, a rarity (Common to Collector), an individual value (IV, 0 to 100 %) and
buffs. Its stats come from all of these, and grow as the card gains XP. Refer to a card by its
number in `/inventory`, or by `latest` for the card you got most recently.

## Duels

`/duel challenge @player` fights with both players' selected cards. Each turn, both players press
**Choose move** and pick an attack or their semblance at the same time; the faster action goes
first. Aura absorbs damage before Health and pays for strong attacks and semblances, so spending it
leaves you exposed. Two missed turns in a row lose the duel. Winning gives XP and Liens, at most ten
rewarded duels per day.

## Commands

### General

| Command | What it does |
|---|---|
| `/begin` | Create your profile |
| `/profile` | Your level, XP, Liens, gold stars and boxes |
| `/settings` | Choose which direct messages the bot sends you |
| `/help` | The help menu |
| `/stats` | Bot-wide statistics |
| `/invite` | Link to add the bot to a server |

### Inventory

| Command | What it does |
|---|---|
| `/inventory` | Your cards, with filters: `name`, `rarity`, `min_level`, `favorites` |
| `/info [card]` | One card in detail (your selected card by default) |
| `/select card` | Choose the card you play with |
| `/compare card1 card2` | Two cards side by side |
| `/favorite add\|remove\|list` | Mark cards as favorites; favorites can't be released |
| `/remove card` | Release a card for Liens |
| `/balance` | Your Liens, Liens locked in auctions and gold stars |

### Boxes, shop and rewards

| Command | What it does |
|---|---|
| `/open` | Open a box |
| `/shop view` / `/shop buy` | XP boosts, boxes, box exchanges, backpack slots, special boxes |
| `/daily` | Daily reward after voting on top.gg |
| `/star` | One-time reward for starring the GitHub repository |

### Market and trades

| Command | What it does |
|---|---|
| `/listings add\|list\|remove` | Sell a card at a fixed price |
| `/auctions add\|list` | Sell a card to the highest bidder |
| `/trades start` | Trade cards and Liens with another player |

The market and trades also have a web page, linked from the commands.

### Adventures

| Command | What it does |
|---|---|
| `/mission start card` | Send a card on a one-hour mission |
| `/hunt start card` | Send a card on a four-hour hunt: bigger rewards, but it can fail |
| `/mission status`, `/hunt status` | Time left on your mission or hunt |
| `/dungeons enter` | Explore a dungeon in the browser (three runs, refilled daily) |
| `/duel challenge\|forfeit\|status` | Duel another player |

### Server administrators

| Command | What it does |
|---|---|
| `/config channel #channel` | Where the bot posts server announcements |
| `/config toggle` | Turn duels or market announcements on or off in this server |

### Other

| Command | What it does |
|---|---|
| `/report bug\|issue` | Report a problem; it becomes a GitHub issue |
| `/ping` | Check that the bot answers |

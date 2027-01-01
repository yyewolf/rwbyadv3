# RWBY Adventures

RWBY Adventures is a Discord card game set in Remnant. You collect characters and Grimm as cards,
open boxes, trade and sell on the market, send your cards on missions and hunts, explore dungeons,
duel other players and fight Grimm.

## Getting started

1. Add the bot to your server (`/invite` gives the link) or join a server that has it.
2. Run `/begin` to create your profile. You start with 500 Ⱡ (Liens, the game's currency).
3. Vote for the bot on top.gg: each vote pays Liens at once, more each day of your streak.
   `/daily` shows what your last vote paid.
4. Open your boxes with `/open`, look at your cards with `/inventory`, and pick the card you play
   with using `/select`.

## Currencies

| | How you get it | What it buys |
|---|---|---|
| **Liens (Ⱡ)** | level-ups, daily, missions, duels, selling cards | shop items, market listings and auctions |
| **Dust crystals (✨)** | every 10 levels, and the crystal in a dungeon's rare Dust mine (kept only if you win the run) | card buffs (`/buff` or the Activity forge), special boxes in the shop |

## Cards

Every card has a level, a rarity (Common to Collector), an individual value (IV, 0 to 100 %) and
buffs. Its stats come from all of these, and grow as the card gains XP. Refer to a card by its
number in `/inventory`, or by `latest` for the card you got most recently.

Cards are characters or Grimm (marked 🐺). Normal boxes give characters, and Grimm boxes give
Grimm. Every player gets one Grimm box to start with. Missions take characters, and hunts take
Grimm.

## Duels

`/duel challenge @player` fights with both players' selected cards. **Accept** opens the duel in
the Activity, and anyone in the channel can open it to watch. Each turn, both players pick an
attack or their semblance at the same time; attacks clash, and the winner of the clash hits
harder. Aura absorbs damage before Health and pays for strong attacks and semblances, so spending
it leaves you exposed. Two missed turns in a row lose the duel. Giving up pays only the other
side, and a duel given up in its first 3 turns pays nobody. Winning gives XP and Liens: the
first 3 rewarded duels of the day pay in full, the next 3 pay half, the rest a quarter, and
nothing after 10.

## Trades

`/trades start with:@player` opens the trade Activity on a new offer: pick cards and Liens to give
and to ask for, then send it. The player gets a DM with an **Open offer** button. Without `with`,
`/trades start` opens your inbox: offers you received, offers you sent, and the history.

The receiver can accept, decline or counter (a counter closes the offer and sends a new one the
other way). The sender can cancel. Nothing is locked while an offer is open, so cards and Liens are
checked when it is accepted: if something changed, the trade fails and nothing moves. Offers
expire after 7 days. You can have 5 open offers at a time, and one open offer per pair of players.
Trades have no tax.

## Grimm fights and arenas

`/grimm fight` opens the Activity and sends your selected card against a random Grimm close to its
level; Home starts one too. It plays on the duel screen, but the Grimm answers at once, so every
move resolves a full turn. A win gives XP and Liens,
shrinking within the day like duel rewards. `/grimm flee` gives up; two missed turns count as fleeing.

Now and then a boss Grimm appears in an active server: an **arena**. Press **Join** to fight your
own copy of the boss with your selected card. All players' damage comes off one shared health bar.
If it empties within 15 minutes, everyone who dealt at least 2 % of it shares Liens and XP by
damage, and the top damage dealer gets a Grimm box. If time runs out, nobody gets anything.

## Commands

### General

| Command | What it does |
|---|---|
| `/begin` | Create your profile |
| `/play` | Open the game's Activity on its Home screen |
| `/profile [user]` | A profile banner: level, XP, wallet, cards, boxes, selected card and badges |
| `/settings` | Choose which direct messages the bot sends you |
| `/help` | The help menu |
| `/stats` | Bot-wide statistics |
| `/invite` | Link to add the bot to a server |

### Inventory

| Command | What it does |
|---|---|
| `/inventory` | Your cards, with filters: `name`, `rarity`, `type`, `min_level`, `favorites` |
| `/info [card]` | One card in detail (your selected card by default) |
| `/select card` | Choose the card you play with |
| `/compare card1 card2` | Two cards side by side |
| `/favorite add\|remove\|list` | Mark cards as favorites; favorites can't be released |
| `/remove card` | Release a card for Liens |

### Boxes, shop and rewards

| Command | What it does |
|---|---|
| `/open` | Open a box |
| `/shop view` (with Buy buttons) / `/shop buy` | XP boosts, boxes, Grimm boxes, box exchanges, backpack slots, special boxes |
| `/daily` | What your last top.gg vote paid |
| `/star` | One-time reward for starring the GitHub repository |

### Market and trades

| Command | What it does |
|---|---|
| `/market link` | The market website, where cards are bought and auctions bid on |
| `/market listings add\|remove\|view` | Sell a card at a fixed price |
| `/market auctions add\|view` | Sell a card to the highest bidder |
| `/trades start [with]` | Open the trade Activity: build an offer for a player, or see your offers |

The market has a web page, linked from its commands. Trades happen in the Activity.

### Adventures

| Command | What it does |
|---|---|
| `/mission start card` | Send a character on a one-hour mission |
| `/hunt start card` | Send a Grimm on a four-hour hunt: bigger rewards, but it can fail |
| `/mission status`, `/hunt status` | Time left on your mission or hunt |
| `/dungeons` | Explore a dungeon in the browser (three runs, refilled daily) |
| `/duel challenge\|forfeit\|status` | Duel another player |
| `/grimm fight\|flee\|status` | Fight a Grimm on your own |

### Server administrators

| Command | What it does |
|---|---|
| `/config channel #channel` | Where the bot posts server announcements |
| `/config toggle` | Turn duels, arenas or market announcements on or off in this server |

### Other

| Command | What it does |
|---|---|
| `/report bug\|issue` | Report a problem; it becomes a GitHub issue |
| `/ping` | Check that the bot answers |

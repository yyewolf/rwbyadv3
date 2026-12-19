# Public /stats page

Status: implemented on main.

## Intent

A public page, no login, that is satisfying to watch: card pulls land live,
one by one, and the numbers tick up with them. Nothing on it says who pulled.

Non-goals: player counts, Liens or Dust supply, anything from alt detection,
sound, history charts. Anti-goal: spoiling a pull before its owner sees it.

## Approaches

- **Recent pulls (picked by the owner):** cards are the page, numbers support them.
- The scoreboard: counters and a chart first, the feed as a ticker. Simpler,
  but too close to the admin page.

Transport: Postgres NOTIFY was the first idea. The bot runs as one replica by
design, so an in-process feed does the same without a dedicated connection.
It is a typed feed (`internal/pulls`) and not `internal/events`: that bus
carries only an id and delivers out of order.

## Data

`card.created` ledger events hold every pull (type, rarity, iv). The ledger
starts with the monitoring release, so nothing on the page claims "all time".
Each box makes one card, so there is no separate "boxes opened" number.

## Feed (internal/pulls)

- `Publish(cards)` is called once per open, after its transaction commits.
- The whole open is released 10 to 20 seconds later (random). That covers the
  player's own reveal and blurs who pulled. Stats change at release too.
- Keeps in memory the latest 24 pulls and the stats. Filled from the ledger
  once at startup; only the older pages below read the database after that.
- Days are UTC. Today's numbers reset at midnight even with no pull.
- Public `at` is the release time. For pulls loaded at startup it is the
  ledger time plus 15 seconds, cut to the minute (live ones to the second), so
  the delay cannot be undone.
- A subscriber has a buffer of 16 messages. One that falls behind is dropped;
  its browser reconnects and gets a fresh snapshot.

## Stream contract: GET /apis/stats/sse

Event `snapshot`, once on connect, and again when the UTC day changes:

```json
{
  "pulls": [
    {"key": 41, "cardType": "ruby", "name": "Ruby Rose", "rarity": 4,
     "grimm": false, "iv": 92.31, "at": "2026-12-18T10:00:00Z"}
  ],
  "stats": {
    "today": 1284,
    "week": 8120,
    "byRarity": [702, 340, 160, 71, 9, 2],
    "bestToday": {"key": 12, "cardType": "weiss", "name": "Weiss Schnee",
      "rarity": 3, "grimm": false, "iv": 99.1, "at": "2026-12-18T08:00:00Z"},
    "lastCollector": null
  }
}
```

`pulls` is newest first, at most 24. `week` is the last 7 UTC days, today
included. `byRarity` is today's count for rarities 0 to 5. `bestToday` and
`lastCollector` (rarity 5, any day) are a pull or null.

Event `pulls`, once per released open: the same shape. `pulls` holds only the
new ones, in opening order (oldest first), at most 24; `stats` is the totals
after all of them.

`key` is the card id encrypted with a key derived from the bot token. A pull
has the same one live and in the older pages, also after a restart, and it
says nothing about the card. No player id, card id, event id or box goes out.

A `: ping` comment goes out every 25 seconds. At most 500 streams are open at
once; the next one gets 503.

`withStreams` in web/routes.go must keep the request's own cancellation, or a
stream never ends when its visitor leaves.

## Older pulls: GET /apis/stats/pulls?before=<key>

`{"pulls": [...], "more": true}`: the 24 pulls that follow the one with that
key, newest first, from the ledger. Times are cut to the minute. Pulls under
30 seconds old are left out, as they may still wait for their release; the
stream brings those. An unknown key gets 404. At most 4 of these reads run at
once.

The live list is in release order and the ledger in pull order, so where the
two meet a pull from the same few seconds can be missing.

## Page (/stats/)

- Big count of cards pulled today.
- Today's split by rarity.
- Recent pulls: GameCards, newest first. New pulls are queued and land one by one,
  faster when many wait. Numbers tick as each card lands and end exactly on
  the server's stats.
- The list has no limit: older pulls load as its end comes near.
- While the visitor is past the start of the list, new pulls wait behind an
  "N new pulls" button, so the cards being read never move. When landings at
  the top push the list past 120 cards, it is cut back to 24.
- Legendary (4) and Collector (5) get a bigger entrance in their tier colour.
- Best IV today, last Collector, pulled this week, above the list.
- Quiet times still show the recent pulls and running "3 min ago" labels.
- Reduced motion: cards and numbers just appear.
- Linked from the landing page.

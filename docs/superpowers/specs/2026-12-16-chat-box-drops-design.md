# Chat box drops (#136)

## Intent

v2 dropped loot boxes while players chatted; v3 does not. Bring the drops
back, announced, with a limit that spam cannot beat.

## Approaches

| | What players see | Trade-off |
|---|---|---|
| **Announced drops** (chosen) | A message when a box drops | Visible, but adds bot messages, so servers need an off switch |
| Silent drops | The box appears in the inventory | No noise, but the feature goes unnoticed |
| No port | Nothing | No new box supply |

The owner picked announced drops.

## Rules

- A guild message from a player who has run `/begin` rolls for a drop, at
  most once every 30 seconds per player. DMs never roll.
- Each roll drops a box 15 times in 1000.
- A dropped box is rare 5 times in 100, classic otherwise.
- At most 3 drops per player per day, counted in `player_limits` and reset
  by the midnight cleanup with the other daily counters.
- A server with the "Box drops" toggle off drops nothing. On by default.
- A selected card is not needed.

## Announcement

One line naming the player and the box, pointing at `/open`, with no ping.
It goes to the server's announcement channel when one is set, else to the
channel of the message, as arenas do. A failed post is logged; the box is
still the player's.

## Non-goals

- Judging message content: the bot has no message content intent.
- A luck boost on drop odds.
- Special or set boxes from chat.

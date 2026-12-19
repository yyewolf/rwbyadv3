# Live trade inbox

Date: 2026-12-19 · Status: approved by the owner (issue #133). The approach below is a builder call.

## Intent

The trade inbox in the Activity loads once: on mount, and when a closed screen
goes back to it. A new offer reaches a player only through its DM. While the
inbox sits open, the list goes stale and the receiver has no sign of it short
of leaving and coming back.

The inbox should keep itself current while it is on screen.

## Approach

Polling, not a push. Trades are asynchronous and nobody waits on the inbox;
`GET /apis/trades/inbox` already answers with everything the screen needs, so a
push (an SSE stream or a live hub room) buys seconds the screen does not need
at the cost of a new per user feed. The issue asks for polling first.

The server does not change.

## Behavior

- While the trades screen shows the inbox, poll every 30 s.
- A hidden tab does not poll. When it shows again, refresh once right away.
- Any other screen (offer, counter, editor) stops the polling: no fetches.
- A poll that fails stays silent: the current list stays, the next tick tries
  again. Only explicit loads (mount, back to the inbox) may show an error.
- A poll answer that lands after the user left the inbox is dropped.
- New offers just appear: the list and the tab counts update in place. No
  badge on Home.
- A change a background poll caught also nudges: one quiet line per change
  above the list ("New offer from Yang.", "Weiss accepted your offer.") and a
  soft paper rustle, at reduced gain. Changes the user caused themselves stay
  silent. The lines clear on the next quiet poll or when the user navigates.

## Non-goals

- Refreshing a single open offer view: accepting a stale offer already fails
  cleanly with "This offer is no longer open."
- Pending offer counts anywhere but the inbox itself.
- SSE or a live hub room for trades.

## QA

`/activity/trade-preview` gains a `?s=live` scene: a third incoming offer
arrives a few seconds in and the list picks it up on the next poll, so the
refresh can be watched without a server. The scene shortens the interval.

# Trades as a Discord Activity — design

Status: implemented on feat/trading (approved by the owner 2026-12-14). Branch `feat/trading` (stacked on `feat/duel-activity`).

## Intent

Trading today is half-built:
- `/trades start @player` links to a browser page where you pick cards. The server checks ownership and caps you at 5 open offers, then DMs both players.
- Nothing can complete a trade. The DM's Accept and Decline buttons are wired to nothing (the handler in `internal/commands/trades/command.go` is commented out, and the button ids `accept_trade`/`decline_trade` don't match its route). No code moves cards.
- Liens can't be offered, though `/trades` is documented as "cards and Liens".
- Offers never expire and can't be cancelled.

The owner wants trading to work, and to live in the Discord Activity so players stay in Discord instead of going to the browser.

Trades stay **asynchronous**: one player sends an offer, and the other answers whenever they like. This is the historical model, and the one Steam moved to.

## Goals

- `/trades start @player` **launches the Activity directly** on a new-offer screen with that player. No intermediate "open" button.
- The offer screen shows your cards and theirs side by side, plus a Liens amount on each side. Trades carry **cards and Liens only**.
- The receiver gets a DM. Its button opens the Activity on that offer, where they **accept, decline or counter**.
- **Counter-offer** (Steam style): edit the offer and send it back. The old offer is closed as `countered`, and the new one goes the other way.
- **The sender can cancel.** Offers **expire after 7 days**.
- **Validation happens at accept**, Steam's model: nothing is locked while an offer is open. Accepting runs one transaction that re-checks everything. If anything changed, the trade fails cleanly and the offer is closed as `failed` with a reason.
- A **trades inbox** in the Activity: received offers, sent offers, and recent history.
- The old browser trade page and its broken DM buttons are retired.
- Uses the new design (`@rwby/design-core`), like the duel screen.

## Non-goals

- Live updates. The inbox refreshes on open and on action; polling can be added later if needed.
- Trading boxes, shop items or anything other than cards and Liens.
- A live, synchronous trade table.
- Matchmaking or a public trade board.

## Anti-goals

- Cards or Liens duplicated or lost by a race: two accepts, an accept racing a market sale, two offers sharing a card.
- Freezing a player's cards for days because they're in an open offer.
- A trade succeeding when one side no longer has room in their backpack.

## Approaches considered

- **A. Plain HTTP endpoints called from the Activity (chosen).** The inbox and actions use request/response, the same way the Activity already loads its start-up state. Most of the existing `/apis/trades` handler shapes are reused. Cost: a new incoming offer appears only when the inbox is refreshed or reopened, which is fine for async trades. If it matters later, add polling.
- **B. A trade room in the live hub, like duels.** Instant updates, but a lot more code and another concurrent room type for something nobody waits on. Rejected.
- Rejected without sketching: keeping the browser page (it defeats the purpose), and a hybrid browser plus Activity.

## How it works

### Launching with context

An Activity launch can't carry parameters, so the server remembers why the player launched:
- `/trades start with:@player` stores a **trade intent** for the invoking player, `{target player}`, then answers with `LaunchActivity`. This uses the same call duels and dungeons use.
- The DM button on an offer stores an intent `{trade id}` and launches.
- An intent lives a few minutes and is consumed by the Activity's landing.
- The Activity's landing order becomes: pending trade intent → own duel → channel duels → dungeon → arena/lobby.
- *Builder's call:* where the intent lives. A small table is fine. It must survive the bot and game running as separate processes, so it can't be in memory.

### Data

The `trades` row gains:
- `status`: `pending`, `accepted`, `declined`, `cancelled`, `expired`, `countered` or `failed`.
- `offer_liens` and `receive_liens`, replacing the single `liens` column.
- `expires_at` (created + 7 days), `closed_at`, and `fail_reason`.
- An optional `parent_id` for the counter-offer chain.

*(My call)* Existing rows are closed as `expired` by the migration: their DM buttons never worked, and the old request couldn't set Liens, so the old `liens` column is always 0 and is dropped.

All of this needs a migration (`cmd/migrate`; `task db-check` must stay green).

Expiry is **lazy**: a pending row past `expires_at` is treated as expired everywhere: listing, accept, and the open-offer count. A job may sweep rows to `expired`, but correctness must not depend on it.

### Rules (all pinned in the trades rulebook golden)

**Creating an offer:**
- At most **5 pending outgoing offers** per player.
- At most one pending offer per pair of players, **in either direction** *(my call)*. A counter replaces it. `/trades start` with someone you already have a pending offer with opens that offer instead of a new one.
- No trading with yourself or with a non-player.
- The offer must not be empty.
- Liens amounts must be ≥ 0, and the sender must have their side's Liens right now.
- Every offered card must belong to its side and be available: not listed, auctioned or on a mission (`Cards.Available`).
- A card may sit in several pending offers. *(My call)* The picker shows it with an "in another offer" badge rather than hiding it. Listing a card on the market doesn't cancel offers; accept simply fails for them.

**Accepting** runs one transaction:
- Lock both players' rows (`FOR UPDATE`) in a fixed order, so two crossing trades can't deadlock.
- Re-check that the offer is still pending and not expired.
- Re-check every card's owner and `Available` flag, and each side's Liens (`AvailableBalance`).
- Re-check each side's free backpack slots after the swap: cards in minus cards out ≤ free slots. Free slots means `Player.AvailableSlots(BackpackSize)`, that is `BackpackLevel × BackpackSize − (cards owned + BackpackReservedSlots)`, the same rule the market purchase uses. Every owned card counts, the selected one included. A player already over the limit can still receive cards, as long as they give away at least as many as they get.
- **No tax on trades** (owner decision): Liens move in full, unlike the market's 13.5 %. Pinned in the rulebook so a change shows.
- Liens use `Player.AvailableBalance()` (the wallet; auction bids have already left it). Pending offers do **not** reserve Liens; accept re-checks them.
- Move the cards: owner, `Available = true`, metadata location `inventory`.
- Move the Liens, clear a traded-away `SelectedCardID`, and mark the row `accepted`.
- On a failed check, roll back. *(My call)* What happens next depends on whose side broke:
  - **The accepter's own side** (their backpack is full, they lack the Liens, or one of their cards is listed): the offer **stays pending**. They get the reason and can fix it and retry.
  - **The other side** (the sender's card is gone or listed, or the sender lacks Liens or slots): the row is marked `failed` with a reason, and the sender is DMed.

**Other actions:**
- **Decline:** receiver only. **Cancel:** sender only. **Counter:** receiver only. Counter creates the new offer and closes the old one as `countered` in one transaction.
- Only one of two concurrent actions on the same offer may win. A conditional update on `status = 'pending'` settles it; the loser gets "this offer is no longer open".

### Notifications

`notifications.DispatchDm` under the existing `DmCategoryTrades`:
- **The receiver** gets a DM for a new offer or counter, with an "Open offer" button that stores the intent and launches the Activity.
- **The sender** gets a DM for accepted, declined or failed.
- Expiry and cancellation send nothing.

The old `accept_trade` / `decline_trade` buttons on existing DMs get a stub reply: "Trades are now handled in the Activity — use `/trades`." This is the same idea as the legacy duel buttons.

Discord allows launching an Activity from a bot DM (owner confirmed), so the DM button launches directly.

### Commands

- `/trades start with:@player`: stores the intent, then launches the Activity.
- `/trades` with no target (*my call:* make `with` optional, or add `/trades inbox`): launches the Activity on the inbox.

### HTTP API (Activity)

*(My call)* The same handlers serve both, with no parallel API. These are served for the Activity behind `discordproxy.RequireProxy` and authenticated by the Activity session, the same way `/apis/arena/state` is. Today the huma auth middleware reads only the `session` cookie, while `web/session` already accepts `Authorization: Bearer`. The builder makes the trade endpoints accept the Activity's session.

| Endpoint | Purpose |
|---|---|
| `GET /apis/trades/inbox` | received, sent, and the last 20 closed offers |
| `GET /apis/trades/intent` | consume the pending intent, if any |
| `GET /apis/trades/self/cards`, `GET /apis/trades/{playerId}/cards` | tradable cards (existing; paginate or search if large) |
| `POST /apis/trades/{playerId}` | create an offer `{offer[], receive[], offerLiens, receiveLiens}` |
| `POST /apis/trades/offer/{id}/accept`, `/decline`, `/cancel`, `/counter` | actions |

Errors are short sentences shown as-is in the UI (the `FriendlyError` pattern from duels).

### Client (`www/src/lib/trade/`)

```
┌ Trade with Weiss ───────────────────────── expires in 6d ┐
│ You give                     │ You get                    │
│ [card][card][+]              │ [card][+]                  │
│ Liens [   250 ]              │ Liens [     0 ]            │
├──────────────────────────────┴────────────────────────────┤
│ picker: search · rarity filter · grid of cards            │
│                    [ Cancel ]   [ Send offer ]            │
└───────────────────────────────────────────────────────────┘
```

- The received-offer view is the same layout, read-only, with **Accept / Decline / Counter**. Counter makes it editable with the sides swapped.
- The inbox has tabs for Received, Sent and History, with status chips.
- Layout must work at 390×844 and on desktop. On mobile the two sides stack.
- Built with `@rwby/design-core`. A dev-only preview route like `/activity/duel-preview` helps screenshots and review.

### Retiring the old page

Remove `www/src/routes/trade/` and the old `www/src/lib/trades.ts` once the Activity covers it. Any `/trade/` link anywhere then points to `/trades` instead.

## Testing

- Rulebook golden for the trade rules: limits, expiry, validation matrix.
- DB tests (`TEST_DATABASE_URL`, throwaway Postgres) for accept:
  - the happy path with cards and Liens both ways;
  - each failure reason;
  - two concurrent accepts;
  - accept racing a market listing of the same card;
  - two offers sharing one card, where the second accept fails cleanly;
  - crossing trades with no deadlock.
- vitest for client-side offer building and validation.

## Left to the builder

The intent storage shape, the card picker's paging and search, whether an expiry sweep job is worth it, and the exact copy of the DM messages.

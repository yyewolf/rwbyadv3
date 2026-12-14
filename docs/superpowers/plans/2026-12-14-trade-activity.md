# Trade Activity Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make trades work end to end, as async offers of cards and Liens handled in the Discord Activity: create, accept, decline, counter, cancel, and expire.

**Architecture:**
- A new domain package `internal/trades` owns the rules and every state change, each in one DB transaction.
- `web/trades` becomes a thin huma layer over it. It already authenticates the Activity through `Authorization: Bearer`; see `web/auth/discord/middleware.go`.
- `/trades` stores a short-lived **intent** row, then calls `event.LaunchActivity()`. The Activity's landing consumes the intent and opens the trade screen.

**Tech Stack:** Go (disgo v0.20, huma v2, ant ORM + goose migrations), SvelteKit 5 + `@rwby/design-core`, vitest.

**Spec:** `docs/superpowers/specs/2026-12-14-trade-activity-design.md`

## Global Constraints

- **Trade contents:** cards and Liens only. **No tax** on trades.
- **Limits:**
  - At most **5** pending outgoing offers per player (`MaxOpenTrades = 5`).
  - At most **one pending offer per pair of players, in either direction**.
- **Lifetime:**
  - Offers **expire 7 days** after creation (`OfferLifetime = 7 * 24 * time.Hour`).
  - Expiry is **lazy**: a pending row past `expires_at` counts as expired everywhere.
- **Statuses** (exact strings): `pending`, `accepted`, `declined`, `cancelled`, `expired`, `countered`, `failed`.
- **Validation happens at accept; nothing is locked while an offer is open.** Cards must have `Available = true`. Liens use `Player.AvailableBalance()`. Free slots use `Player.AvailableSlots(cfg.App.BackpackSize)`. A player over the limit can still receive cards when they give at least as many as they get.
- **A failed accept:**
  - If the accepter's own side broke, the offer stays `pending` and the error is returned.
  - If the other side broke, the row becomes `failed` with `fail_reason` and the sender is DMed.
- **Who may act:**
  - **Decline:** the receiver only.
  - **Cancel:** the sender only.
  - **Counter:** the receiver only. It runs in one tx: old row `countered`, new row pending in the opposite direction with `parent_id`.
- **Concurrent actions:** exactly one wins, via an update conditional on `status = 'pending'`. The loser gets "This offer is no longer open."
- **Lock order:** player rows are locked `FOR UPDATE` in ascending ID order, so crossing trades can't deadlock.
- **Errors** are short sentences shown as-is in the UI (`FriendlyError`, like `internal/duels/friendly.go`).
- **Landing order:** trade intent → own duel → channel duels → dungeon → arena/lobby.
- **Layout** must work at **390×844** and on desktop.
- **Process rules:**
  - Go commands run as `GOFLAGS=-p=2 GOMAXPROCS=4 GOTMPDIR=$HOME/.cache/gotmp nice go …`. `/tmp` is a small tmpfs.
  - Commits are local and GPG-signed (`git commit -S`). Every message ends with `Claude-Session: https://claude.ai/code/session_01TrgPsaTNxWNeytvPmHu2en`. Never push.
  - Delete files with `gio trash` (the rm guard blocks `rm`). Never edit the cards submodule. Never print secrets from `.env`.
  - Gameplay rules go in rulebook goldens: run `make rules`, and `make rules-update` when the diff is intended.
  - DB tests use `TEST_DATABASE_URL`. Run them against a throwaway container:
    ```
    docker run -d --rm --name trade-testdb -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test -p 55432:5432 postgres:17-alpine
    TEST_DATABASE_URL='postgres://postgres:test@localhost:55432/test?sslmode=disable'
    ```
    Stop the container afterwards.

## Review Focus

1. **Two accepts of the same offer at once** (double-click, two devices). Exactly one transfer happens, and the other gets "no longer open". Task 2 test `TestAcceptConcurrentOnce`.
2. **A card sold or listed on the market between offer and accept.** The trade fails cleanly, nothing moves, the row is `failed`, and the sender is DMed. Task 2 test `TestAcceptSenderCardListed`.
3. **Two crossing offers accepted at the same moment** (A→B and B→A share players). Neither deadlocks and both finish. Task 2 test `TestAcceptCrossingNoDeadlock`.
4. **A player selected their card as active, then traded it away.** Their `SelectedCardID` is cleared, not left pointing at someone else's card. Task 2 test `TestAcceptClearsSelectedCard`.
5. **Activity opened on an offer that expired or closed meanwhile.** The view loads read-only with its status, and the actions don't appear. Task 5 vitest `offerActions(closed) is empty` plus Task 4 test `TestOfferViewExpired`.

---

### Task 1: Data model, migration and offer creation

**Files:**
- Modify: `internal/models/models.go` (the `Trade` struct and its `Configure`). Add a `TradeIntent` model.
- Modify: `internal/models/enums.go`: add `TradeStatus`.
- Create: the migration `internal/models/migrations/00016_trade_offers.up.sql`, via `go run ./cmd/migrate diff trade_offers`, then hand-edit.
- Create: `internal/trades/{rules.go, errors.go, create.go, query.go}`, plus `internal/trades/create_db_test.go`, `internal/trades/rules_test.go` and `internal/trades/testdata/rules.golden`.
- Modify: `web/trades/rules_test.go`. Its rulebook moves to `internal/trades`, so trash the web golden and the web test.

**Interfaces (produces):**
```go
// models
type TradeStatus string // TradePending="pending", TradeAccepted, TradeDeclined, TradeCancelled, TradeExpired, TradeCountered, TradeFailed
type Trade struct {
    ID uuid.UUID; CreatedAt, UpdatedAt time.Time
    InitiatorID, ReceiverID string
    OfferCards, ReceiveCards []string   // card UUIDs (existing columns)
    OfferLiens, ReceiveLiens int64      // replaces Liens
    Status TradeStatus
    ExpiresAt time.Time
    ClosedAt *time.Time
    FailReason *string
    ParentID *uuid.UUID
    Initiator, Receiver *Player
}
type TradeIntent struct { PlayerID string /*PK*/; TargetID *string; TradeID *uuid.UUID; CreatedAt time.Time }

// internal/trades
const MaxOpenTrades = 5
const OfferLifetime = 7 * 24 * time.Hour
const IntentLifetime = 10 * time.Minute
type Offer struct { Give, Get []uuid.UUID; GiveLiens, GetLiens int64 } // from the sender's view
type Service struct { DB *models.DB; BackpackSize int; Now func() time.Time; Notify Notifier }
type Notifier interface { Offered(ctx context.Context, t *models.Trade); Closed(ctx context.Context, t *models.Trade) } // Task 3 implements DMs; tests use a fake
func (s *Service) Create(ctx context.Context, senderID, receiverID string, o Offer) (*models.Trade, error)
func (s *Service) Pending(ctx context.Context, a, b string) (*models.Trade, error)  // the open offer between two players, either direction, or nil
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*models.Trade, error)    // status reported as expired when pending and past ExpiresAt
func IsOpen(t *models.Trade, now time.Time) bool
// errors (errors.go): ErrSelfTrade, ErrNoPlayer, ErrEmptyOffer, ErrNegativeLiens, ErrTooManyOffers, ErrPairOpen,
// ErrNotYourCard, ErrTheirCard, ErrCardBusy, ErrNotEnoughLiens, ErrNotOpen, ErrNotYours, ErrYourSlots, ErrTheirSlots, ErrTheirLiens
func FriendlyError(err error) string // short sentence per error, "" for unknown
```

- [ ] **Step 1: Write the failing DB tests** in `create_db_test.go`. Use a `testDB(t)` helper shaped like `internal/dungeons/run_db_test.go`, and a fixed `Now`.
  - `TestCreateHappy`: a 1-card-plus-100-Liens offer for 1 card. The row is `pending`, with `ExpiresAt == now+7d` and `Offered` called once.
  - `TestCreateRejects`: a table test. Each case asserts `errors.Is`:
    - self → `ErrSelfTrade`
    - empty offer (no cards, 0 Liens both ways) → `ErrEmptyOffer`
    - -1 Liens → `ErrNegativeLiens`
    - a 6th pending offer → `ErrTooManyOffers`
    - an open pair in the reverse direction → `ErrPairOpen`
    - a card owned by someone else on the give side → `ErrNotYourCard`; on the get side → `ErrTheirCard`
    - a card with `Available=false` → `ErrCardBusy`
    - GiveLiens greater than the balance → `ErrNotEnoughLiens`
  - `TestCreateIgnoresExpired`: five pending offers past `ExpiresAt` don't count toward the limit, and an expired pair doesn't block a new offer.
- [ ] **Step 2: Run** `go test ./internal/trades/` with `TEST_DATABASE_URL` set. Expected: FAIL (it doesn't compile).
- [ ] **Step 3: Implement** the model fields and `TradeStatus`, run `go run ./cmd/migrate diff trade_offers`, then hand-edit the SQL:
  - Close existing rows first, with a header comment explaining why:
    ```sql
    UPDATE "trades" SET status='expired', closed_at=now(), expires_at=now()
    ```
    Their DM buttons never worked, and the old `liens` column is always 0.
  - Drop `liens`.
  - Add `trade_intents`.

  Then implement `Create`, `Pending`, `Get` and `IsOpen`. `Create` runs in `DB.Tx`: lock the sender row `FOR UPDATE`, then count the open offers and check the pair inside the tx.
- [ ] **Step 4: Write the rulebook** in `internal/trades/rules_test.go`. The section "Trades" holds these rules:
  - open offers per player = 5
  - offer lifetime (days) = 7
  - one open offer per pair (either direction) = yes
  - trade tax = 0 %
  - intent lifetime (minutes) = 10

  Run `make rules-update`, then check that the new golden matches those values.
- [ ] **Step 5: Verify** `go test ./internal/trades/ ./internal/models/` (with the DB), `make db-check`, `make rules`, `go vet ./...` and `gofmt -l .`: all pass and clean.
- [ ] **Step 6: Commit** with the message `feat(trades): offer model, migration and creation rules`.

### Task 2: Accept, decline, cancel and counter

**Files:**
- Create: `internal/trades/{actions.go, accept.go}` and `internal/trades/actions_db_test.go`.

**Interfaces:**
- Consumes: Task 1.
- Produces:
```go
func (s *Service) Accept(ctx context.Context, tradeID uuid.UUID, playerID string) (*models.Trade, error)
func (s *Service) Decline(ctx context.Context, tradeID uuid.UUID, playerID string) (*models.Trade, error)
func (s *Service) Cancel(ctx context.Context, tradeID uuid.UUID, playerID string) (*models.Trade, error)
func (s *Service) Counter(ctx context.Context, tradeID uuid.UUID, playerID string, o Offer) (*models.Trade, error) // o is from the counterer's view; returns the new offer
```

**Accept algorithm** (one `DB.Tx`; the order matters):
1. Load the row `FOR UPDATE`. Error out unless `IsOpen` → `ErrNotOpen`, and unless the player is the receiver → `ErrNotYours`.
2. Lock both player rows `FOR UPDATE` in ascending ID order, and reload them with their cards counted.
3. **Receiver checks first** (errors here keep the offer pending and return):
   - every card on the get side is owned by the receiver and `Available` → `ErrCardBusy` or `ErrTheirCard`, as fits
   - `ReceiveLiens` ≤ the receiver's balance → `ErrNotEnoughLiens`
   - the receiver's slots after the swap → `ErrYourSlots`
4. **Sender checks** (errors here roll back the transfer, then mark the row `failed` with a short `fail_reason` in a **separate** follow-up update, then call `Notify.Closed`, and return the matching error):
   - the sender's cards are owned and `Available`
   - `OfferLiens` ≤ the sender's balance → `ErrTheirLiens`
   - the sender's slots → `ErrTheirSlots`
5. **Transfer:**
   - Each card gets its new `PlayerID`, `Available=true`, and metadata location `inventory`.
   - Liens are moved with `ant.Inc`/`ant.Dec`, with no tax.
   - Clear `SelectedCardID` for any player whose selected card left them.
6. Finish with `UPDATE … SET status='accepted', closed_at=now WHERE id=? AND status='pending'`. If 0 rows change, return `ErrNotOpen`, which rolls back.
7. After commit, call `Notify.Closed`.

Decline, Cancel and Counter use the same conditional update. Counter checks the new offer with `Create`'s rules inside the same tx; the pair check excludes the row being countered.

- [ ] **Step 1: Write the failing DB tests:**
  - `TestAcceptHappy`: cards and Liens move both ways, and the totals are conserved.
  - `TestAcceptReceiverSlotsKeepsPending`: the receiver's backpack is full → `ErrYourSlots`, and the row stays `pending`.
  - `TestAcceptOverLimitButNetZero`: a receiver over the limit can still accept a 1-for-1 offer.
  - `TestAcceptSenderCardListed`: the sender's card has `Available=false` → error, the row is `failed` with a reason, no card moved, and `Closed` is called.
  - `TestAcceptSenderLiensGone` → `ErrTheirLiens`, and the row is `failed`.
  - `TestAcceptExpired` → `ErrNotOpen`.
  - `TestAcceptWrongPlayer` → `ErrNotYours`.
  - `TestAcceptConcurrentOnce`: 8 goroutines accept the same offer. Exactly 1 succeeds, the others get `ErrNotOpen`, and the cards moved once.
  - `TestAcceptCrossingNoDeadlock`: offers A→B and B→A on disjoint cards, accepted concurrently 20 times in a loop. Every accept finishes within 5 s.
  - `TestAcceptSharedCard`: two offers from A give the same card. Accept one; accepting the second fails, and that row is `failed`.
  - `TestAcceptClearsSelectedCard`: after the trade, the sender's `SelectedCardID` is nil.
  - `TestDeclineCancelRoles`: only the receiver may decline, and only the sender may cancel. Wrong roles get `ErrNotYours`; the statuses come out as `declined` and `cancelled`.
  - `TestCounter`: the old row is `countered`, the new row is pending in the reverse direction with `ParentID` set, and `Offered` is called for the original sender.
- [ ] **Step 2: Run** them and expect FAIL.
- [ ] **Step 3: Implement** `accept.go` (above) and `actions.go`. Add the new errors to `FriendlyError`.
- [ ] **Step 4: Run** with `-race` and the DB. Expect PASS. Also run `go vet` and `gofmt`.
- [ ] **Step 5: Commit** with the message `feat(trades): accept, decline, cancel and counter in one transaction`.

### Task 3: Discord side: intents, launch, DMs and legacy buttons

**Files:**
- Create: `internal/trades/intent.go` and `internal/trades/intent_db_test.go`.
- Rewrite: `internal/commands/trades/{command.go, start.go}`.
- Create: `internal/commands/trades/{components.go, notify.go, notify_test.go}`.
- Modify: wherever the trades `Service` is built and shared. Follow how `internal/app/app.go` builds the duels engine once, and add `Trades *trades.Service` to the deps the bot and web both see.

**Interfaces:**
- Produces:
```go
func (s *Service) SetIntent(ctx context.Context, playerID string, targetID *string, tradeID *uuid.UUID) error // upsert, CreatedAt=Now
func (s *Service) TakeIntent(ctx context.Context, playerID string) (*models.TradeIntent, error)            // delete-returning; nil when none or older than IntentLifetime
type DMNotifier struct{ Deps *deps.Deps } // implements Notifier with notifications.DispatchDm, category DmCategoryTrades
```

**Commands and components:**
- **`/trades start with:@player`** → `SetIntent(target)` → `event.LaunchActivity()`. Make `with` optional (and fix its description to "Who to trade with"). Without it, call `SetIntent(nil, nil)`, which opens the inbox.
- **DM for a new offer or counter:** a short embed (the sender's name, counts of cards and Liens each way) and one button, `"/trades/{trade_id}/open"`, labelled "Open offer". It calls `SetIntent(trade id)` → `LaunchActivity()`.
- **DM for accepted, declined or failed:** goes to the sender. A `failed` DM includes the reason. Neither expiry nor cancellation sends a DM.
- **Legacy buttons:** register the old ids `accept_trade` and `decline_trade`. Each replies ephemerally first: "Trades are now handled in the Activity — use `/trades`."

**Steps:**
- [ ] **Step 1: Write the failing tests:**
  - `TestIntentTakeOnce`: take returns the intent once, then nil.
  - `TestIntentExpires`: an intent 11 min old returns nil.
  - `TestIntentReplaces`: the second set wins.
  - `TestOfferedMessage` / `TestClosedMessage` in `notify_test.go`: the pure builders `offeredMessage(t, senderName)` and `closedMessage(t)`. They check the embed text, the button custom id `/trades/<id>/open`, and the reason on `failed`.

  Beware disgo v0.20: builder methods have value receivers, so assign every result.
- [ ] **Step 2: Run** them and expect FAIL.
- [ ] **Step 3: Implement**, then register the routes in `Register`.
- [ ] **Step 4: Verify** with `go test -race ./internal/trades/ ./internal/commands/trades/` (with the DB), then `go build ./...`, `go vet` and `gofmt`.
- [ ] **Step 5: Commit** with the message `feat(trades): /trades launches the Activity; offer DMs open it`.

### Task 4: HTTP API for the Activity

**Files:**
- Rewrite: `web/trades/{handler.go, trade.go, my_cards.go, their_cards.go}`.
- Create: `web/trades/{offers.go, views.go, api_test.go}`.

**Interfaces:**
- Consumes: the Task 1 to 3 `Service`, through the deps.
- Produces these routes under `/apis/trades`, all using the existing `requireAuth`. Bearer already works.

| Method and path | Body | Answer |
|---|---|---|
| `GET /inbox` | — | `{received: OfferView[], sent: OfferView[], history: OfferView[]}`. History is the last 20 closed offers, newest first. |
| `GET /intent` | — | `{intent: null \| {targetId?: string, tradeId?: string, inbox?: true}}`. It consumes the intent. When the target already has a pending pair, the answer becomes `{tradeId}` of that offer. |
| `GET /self/cards`, `GET /{playerId}/cards` | — | the existing card views, plus `inOtherOffer: bool` per card (the card is in any pending offer of its owner) and `available: bool` |
| `POST /{playerId}` | `{give: string[], get: string[], giveLiens: int, getLiens: int}` | `OfferView` |
| `GET /offer/{id}` | — | `OfferView` |
| `POST /offer/{id}/accept`, `/decline`, `/cancel` | — | `OfferView` |
| `POST /offer/{id}/counter` | same as create | `OfferView` (the new offer) |

```ts
OfferView = {
  id, status, expiresAt, failReason?,
  you: 'sender' | 'receiver',
  other: { id, name },
  give: CardView[], get: CardView[],   // from the viewer's side
  giveLiens, getLiens,
  actions: ('accept' | 'decline' | 'counter' | 'cancel')[]  // empty when not open
}
```

Domain errors map to 400 or 409 with the `FriendlyError` text: 409 for `ErrNotOpen`, 403 for `ErrNotYours`, 400 otherwise.

**Steps:**
- [ ] **Step 1: Write the failing tests** with `humatest` and the DB:
  - `TestCreateAndInbox`
  - `TestOfferViewSides`: give and get are swapped for the receiver, and `actions` is `[accept decline counter]` for the receiver and `[cancel]` for the sender.
  - `TestOfferViewExpired`: an expired offer shows status `expired` with empty `actions`.
  - `TestIntentPairRedirect`
  - `TestAcceptConflict409`
  - `TestCardsInOtherOffer`
- [ ] **Step 2: Run** them and expect FAIL.
- [ ] **Step 3: Implement.** Trash the old `discordTradeMessage` code.
- [ ] **Step 4: Verify** `go test -race ./web/trades/` (with the DB), then `go vet` and `gofmt`.
- [ ] **Step 5: Commit** with the message `feat(trades): Activity trade API`.

### Task 5: Activity client

**Files:**
- Create in `www/src/lib/trade/`:
  - `types.ts`, `api.ts` (uses `get`/`post` from `../request`; the bearer is already set)
  - `offer.ts`: pure helpers, with `offer.test.ts`
  - `Trades.svelte`: the inbox
  - `TradeEditor.svelte`: new offer and counter
  - `OfferView.svelte`: a received or sent offer
  - `CardPicker.svelte`
- Create: `www/src/routes/activity/trade-preview/+page.svelte`, a dev-only fixture page like `duel-preview`.
- Modify: `www/src/routes/activity/+page.svelte` to add the `'trades'` view and a "Trades" entry in the lobby.
- Trash: `www/src/routes/trade/` and `www/src/lib/trades.ts`. Point any links to them at the Activity, or remove them (grep `'/trade'`).

**Interfaces (pure, tested):**
```ts
export function offerActions(o: OfferView): Action[]                    // o.actions when status==='pending', else []
export function toggleCard(sel: string[], id: string, max = 25): string[]
export function validateDraft(d: Draft, myLiens: number): string | null // null ok; "Add something to the offer." | "You don't have that many Liens." | "Liens can't be negative."
export function counterDraft(o: OfferView): Draft                       // sides kept from the viewer's perspective, prefilled
export function landingTarget(intent: Intent | null): { view: 'trades'; tradeId?: string; targetId?: string } | null
```

**Screens:**
- **Editor:** the two sides with Liens inputs (see the spec's layout), a picker with search by name and a rarity filter, and the "in another offer" badge.
- **Mobile:** the sides stack and the action bar sticks to the bottom.
- **Inbox:** tabs Received, Sent and History, with status chips.
- **Closed offers** render read-only with their status and `failReason`.
- Use `Button`, `Panel`, `GameCard` and the rest from `@rwby/design-core` (look at how `Duel.svelte` imports them).

**Landing:** before the arena-state fetch's duel check, call `GET /apis/trades/intent`. When `landingTarget` returns a value, show `view = 'trades'` with it.

**Steps:**
- [ ] **Step 1: Write the failing vitest** in `offer.test.ts`:
  - `offerActions(closed) is empty`
  - `toggleCard` adds and removes, capped at 25
  - each message of `validateDraft`
  - `counterDraft` keeps the cards
  - `landingTarget` for null, an inbox, a target and a trade
- [ ] **Step 2: Run** `cd www && npx vitest run` and expect FAIL.
- [ ] **Step 3: Implement** the helpers and the components.
- [ ] **Step 4: Verify:**
  - `npx vitest run` passes, and `npm run check` has no new errors.
  - Run `npm run build`.
  - Screenshot the preview route at 1280×800 and 390×844, for the editor, a received offer and the inbox, into `/tmp/claude-1000/-home-yewolf-workspace-rwbyadv3/470a0b9e-1b57-4f99-90d7-23b5f9d969d9/scratchpad/trade-shots/`, the same way duel screenshots were taken. At 390×844 the action bar must be visible without scrolling.
- [ ] **Step 5: Commit** with the message `feat(www): trade screens in the Activity`.

### Task 6: Docs and wrap-up

**Files:** `docs/index.md` (the "Market and trades" section) and `docs/ROADMAP.md`. Set the spec's Status line to "implemented on feat/trading".

- [ ] **Step 1:**
  - Update the `/trades` docs: what it does now, the 7-day expiry, the 5 open offers, and no tax.
  - Add a ROADMAP entry: trades in the Activity are done. Follow-up: live inbox refresh (polling) if players ask.
- [ ] **Step 2: Verify** the full `go test ./...` (and with the DB, the trades packages), `make rules`, `make db-check`, `cd www && npx vitest run && npm run build`.
- [ ] **Step 3: Commit** with the message `docs: trades in the Activity`.

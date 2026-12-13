# Arena Activity, milestones 1–2 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Open a Discord Activity that logs the player in, then lets everyone in the channel fight a practice Grimm together in real time with their real selected card.

**Architecture:** The www SvelteKit app gains an `/activity/` route that does the Discord SDK handshake and gets a bearer session from a new web API. A new package `internal/arenas/live` holds a pure 20 Hz simulation (`Fight`, ported from `cmd/arenaproto/sim.go`) and a `Hub` that runs one fight per room over websockets. The hub is a module (`-modules …,game` flag) mounted on the web mux, or served alone.

**Tech Stack:** Go 1.x, disgo v0.20.0, ant ORM, huma v2, gorilla/websocket, `crypto/ed25519`; SvelteKit 3 + Svelte 5 (adapter-static, `ssr = false`), `@discord/embedded-app-sdk`, TypeScript, Canvas 2D.

**Spec:** `docs/superpowers/specs/2026-12-13-arena-activity-design.md` (§1 shell, §2 auth, §4 live fight, §4a modules, §8 client). Milestones 3–4 (real arenas, loot, card YAML) get their own plan.

## Global Constraints

- Work lands on `main`; commits are GPG-signed (`git commit -S`) and end with `Claude-Session: https://claude.ai/code/session_01TrgPsaTNxWNeytvPmHu2en`.
- Builds and tests: `GOFLAGS=-p=2 GOMAXPROCS=4 GOTMPDIR=$HOME/.cache/gotmp`. Never `pkill -f`.
- The Activity page may load nothing from outside its own origin (Discord CSP): no Google Fonts, no CDN.
- Auth inside the iframe is `Authorization: Bearer <session id>` (websocket: `?session=<id>`); session ids are `models.Cookie` rows, 7-day expiry, same as the web login.
- Proxy headers: `X-Signature-Ed25519`, `X-Signature-Timestamp`, `X-Discord-Proxy-Payload`; public key from `DISCORD_APP_PUBLIC_KEY` (hex). Accept the signature hex- or base64-encoded.
- OAuth scope: `identify` only. The token exchange sends no `redirect_uri`.
- Dev-only paths (dev login, skipped proxy check) exist only when `cfg.Mode == values.Dev`.
- Card images: `/cdn/cards/<card id>/icon.webp` and `/cdn/cards/<card id>/battle.png`.
- No player cap. Above 24 players in a fight, players farther than one screen (700 px) from the viewer are sent every 4th snapshot.
- Tuning constants start at the prototype's values (`cmd/arenaproto/sim.go`), except card level/IV/rarity, which come from the real card.
- Practice boss: a random Grimm card with attacks, at `arenas.BossLevel` (20), IV 70, rarity 2; pool 9000 + 5000 per *extra* player who has dealt damage; 240 s per round; 8 s end screen, then a new round.

## Review Focus

- A second tab or device of the same player: the newer websocket takes over and the old one is closed with code 4001; the player is not duplicated (Task 6, `TestSecondConnectionReplacesFirst`).
- A player without a selected card opens the Activity: a clear "select a card with /select first" screen, not a dead canvas (Task 6 `TestNoSelectedCardRefused`, Task 7 screen).
- Hostile inputs: NaN/Inf or huge `x`/`y`/`fx`/`fy`, skill indexes out of range, 200 inputs per second: ignored or clamped, never moving faster than the card's speed (Task 5, `TestInputsSanitised`).
- Requests that did not come through Discord in preprod/prod: refused with 401 on `/apis/activity/*` and the websocket (Task 1 tests; Task 6 mounts the middleware).
- Session expiry or bot restart mid-fight: the client reconnects with backoff and shows "reconnecting…", then rejoins the same room (Task 7, manual check in the Task 7 verification step).

---

### Task 1: Proxy signature verification

**Files:**
- Modify: `internal/env/config.go` (add `PublicKey string \`env:"PUBLIC_KEY" envDefault:""\`` to `Discord.App`)
- Modify: `.env.example` (document `DISCORD_APP_CLIENT_ID`, `DISCORD_APP_CLIENT_SECRET`, `DISCORD_APP_BASE_URI`, `DISCORD_APP_PUBLIC_KEY`)
- Create: `web/activity/proxy.go`
- Test: `web/activity/proxy_test.go`

**Interfaces:**
- Produces: `func VerifyProxy(pub ed25519.PublicKey, h http.Header, now time.Time) (*ProxyPayload, error)`; `type ProxyPayload struct { CreatedAt int64 \`json:"created_at"\`; ExpiresAt int64 \`json:"expires_at"\`; Raw map[string]any }`; `func RequireProxy(cfg *env.Config) func(http.Handler) http.Handler`; errors `ErrProxyTimestamp`, `ErrProxyExpired`, `ErrProxySignature`, `ErrProxyMissing`.

- [ ] **Step 1: Write the failing tests** in `proxy_test.go`, signing payloads with a key from `ed25519.GenerateKey`:
  - `TestVerifyProxyAcceptsHexAndBase64` — same payload, signature header hex-encoded then base64-encoded: both return a payload with `CreatedAt == 1700000000`.
  - `TestVerifyProxyTimestampMismatch` — header `X-Signature-Timestamp: 1700000001`, payload `created_at 1700000000` → `errors.Is(err, ErrProxyTimestamp)`.
  - `TestVerifyProxyExpired` — `expires_at` = now−1 → `ErrProxyExpired`.
  - `TestVerifyProxyBadSignature` — payload byte flipped → `ErrProxySignature`.
  - `TestVerifyProxyMissingHeaders` → `ErrProxyMissing`.
  - `TestRequireProxyDevWithoutKey` — `Mode: values.Dev`, empty key: an unsigned request reaches the next handler (200).
  - `TestRequireProxyProdWithoutHeaders` — `Mode: values.Preprod`, key set, unsigned request → 401.
- [ ] **Step 2: Run** `go test ./web/activity/ -run Proxy` — expect FAIL (undefined).
- [ ] **Step 3: Implement** `proxy.go`. The signed message is the base64-*decoded* payload bytes. Order: missing → decode payload JSON → `strconv.FormatInt(CreatedAt)` equals timestamp header → `ExpiresAt >= now.Unix()` → `ed25519.Verify`. Signature decoding: if it is 128 hex chars decode hex, else std base64. `RequireProxy` parses the hex key once; empty key in dev mode skips the check, empty key elsewhere refuses everything with 401 and logs once at startup.
- [ ] **Step 4: Run** `go test ./web/activity/` — PASS; `go vet ./web/activity/` clean.
- [ ] **Step 5: Commit** `feat(activity): verify Discord proxy request signatures`.

### Task 2: Activity auth API and bearer sessions

**Files:**
- Modify: `web/session/session.go` (add `CreateSession`)
- Modify: `web/auth/discord/handler.go` (`CallbackLogin` uses `CreateSession`)
- Modify: `web/auth/discord/middleware.go` (bearer before cookie)
- Create: `web/activity/handler.go`, `web/activity/oauth.go`
- Modify: `web/routes.go` (register the activity handler; root redirect)
- Test: `web/activity/handler_test.go`, extend `web/web_test.go`

**Interfaces:**
- Consumes: Task 1 `RequireProxy`.
- Produces:
  - `func CreateSession(ctx context.Context, db *models.DB, playerID string) (string, error)` in `web/session`.
  - `func SessionID(r *http.Request) string` in `web/session` — bearer token if `Authorization: Bearer …`, else the `session` cookie, else "".
  - `type OAuth interface { Exchange(ctx context.Context, code string) (accessToken string, err error); UserID(ctx context.Context, accessToken string) (string, error) }` with the real implementation in `oauth.go` (`oauth2.Config` with empty `RedirectURL`, disgo `Rest.GetCurrentUser`).
  - `func NewHandler(d *deps.Deps, api huma.API, mux *http.ServeMux, oauth OAuth)` registering, all behind `RequireProxy`:
    - `GET /apis/activity/config` → `{"clientId": "...", "dev": bool}`
    - `POST /apis/activity/token` body `{"code"}` → `{"accessToken", "session"}`; 404 `{"error":"no_player"}` when the Discord user has no `Player` row; 403 on a bad code.
    - `POST /apis/activity/dev-login` body `{"playerId"}` → `{"session"}`; route registered only in dev mode.
    - `GET /apis/activity/me` (auth required) → `{"id","name","selectedCard": {"id","cardType","name","level"} | null}`.
  - Root redirect: `GET /{$}` with a `frame_id` query parameter → 302 to `/activity/?` + the original query; without it, the landing page as today.

- [ ] **Step 1: Write the failing tests** (Postgres-backed like the existing `web_test.go`; a fake `OAuth`):
  - `TestTokenCreatesSession` — fake exchange returns user `"42"`, player 42 exists → 200, the returned session's `Cookie` row has `PlayerID "42"` and expires in ~7 days.
  - `TestTokenUnknownPlayer` → 404 with `no_player`.
  - `TestBearerSessionAuthorizesAPI` — `GET /apis/activity/me` with `Authorization: Bearer <id>` → 200 and the player's name; with no auth → 401/redirect as other routes do today.
  - `TestDevLoginOnlyInDev` — preprod mode: `POST /apis/activity/dev-login` → 404/405.
  - `TestRootRedirectsDiscordFrame` — `GET /?frame_id=abc&instance_id=i` → 302 `Location: /activity/?frame_id=abc&instance_id=i`.
- [ ] **Step 2: Run** `go test ./web/...` — new tests FAIL.
- [ ] **Step 3: Implement.** `RequireAuth` reads `ctx.Header("Authorization")` first; the rest of the session lookup is unchanged. `/me` reads the player with `models.WithSelectedCard`.
- [ ] **Step 4: Run** `go test ./web/... ./internal/...` and `go vet ./...` — PASS.
- [ ] **Step 5: Commit** `feat(activity): token exchange, bearer sessions and activity config API`.

### Task 3: Activity shell in www

**Files:**
- Modify: `www/package.json` (add `@discord/embedded-app-sdk`)
- Create: `www/static/fonts/PixelifySans-*.woff2` (400, 600, 700; OFL licence file beside them) and `@font-face` rules in `www/src/app.css`
- Create: `www/src/lib/activity/discord.ts`, `www/src/routes/activity/+page.svelte`
- Modify: `www/src/lib/request.ts` (send the bearer when one is set)

**Interfaces:**
- Consumes: Task 2 endpoints.
- Produces: `export type ActivitySession = { session: string; playerId: string; instanceId: string; guildId: string | null; channelId: string | null; sdk: DiscordSDK | null }`; `export async function connectActivity(): Promise<ActivitySession>` (throws `NoPlayerError`, `OutsideDiscordError`); `export function setBearer(session: string): void` in `request.ts`.

- [ ] **Step 1: Implement `connectActivity`.** In Discord (`frame_id` in the URL): `GET /apis/activity/config` → `new DiscordSDK(clientId)` → `await sdk.ready()` → `sdk.commands.authorize({ client_id, response_type: 'code', state: '', prompt: 'none', scope: ['identify'] })` → `POST /apis/activity/token` → `sdk.commands.authenticate({ access_token })` → `setBearer(session)`. Outside Discord: if config says `dev` and the URL has `?dev=<playerId>`, `POST /apis/activity/dev-login` and use `instanceId = 'dev'`; else throw `OutsideDiscordError`.
- [ ] **Step 2: Implement the route.** States: connecting, "open this from Discord", "play the bot once first" (`NoPlayerError`), greeting `Hello <name>` with the selected card's icon (`/cdn/cards/<cardType>/icon.webp`) or "select a card with /select". Pixelify Sans from `/fonts/`. Task 7 replaces the greeting with the game.
- [ ] **Step 3: Verify the build:** `cd www && npm install && npm run check && npm run build` — no errors; `grep -r "fonts.googleapis" build/activity` → nothing.
- [ ] **Step 4: Verify in Discord (owner's dev app):** run the bot locally with `.env` (`MODE=dev`), `npm run build-dev`, `tailscale funnel 8080`; launch the Activity in a test server → greeting with your name. Also open `http://localhost:8080/activity/?dev=<your id>` → same greeting.
- [ ] **Step 5: Commit** `feat(www): Discord Activity shell with SDK login`.

### Task 4: Card look and skill kinds in `internal/cards`

**Files:**
- Create: `internal/cards/look.go` (moved from `cmd/arenaproto/look.go`, plus `classify` from `sim.go`)
- Test: `internal/cards/look_test.go`

**Interfaces:**
- Produces: `type SkillKind string` with `SkillMelee = "melee"`, `SkillRanged = "ranged"`, `SkillDash = "dash"`; `func AttackKind(a *Attack) SkillKind`; `func BodyOf(def *Card) string` (characters: `light|heavy|caster|ranged`; Grimm: `beast|flyer|giant`); `func PaletteOf(def *Card) []string` (4 hex colours, cached, safe for concurrent use).

- [ ] **Step 1: Write the failing tests:** `TestAttackKindKeywords` (`"Crescent Rose Shot"` → ranged, `"Leap Strike"` → dash, `"Slash"` → melee); `TestBodyOfOverrides` (`ruby` → light, `yang` → heavy, `nevermore` → flyer, `beowolf` → beast); `TestPaletteOfMainCast` (`ruby` → `["#2b1d24","#b3122e","#1c1c22","#f2d3c0"]`); `TestPaletteOfConcurrent` (100 goroutines, `-race` clean).
- [ ] **Step 2: Run** `go test ./internal/cards/ -run 'Kind|Body|Palette'` — FAIL.
- [ ] **Step 3: Move the code** from the prototype unchanged in behaviour (the function names above are the only API).
- [ ] **Step 4: Run** `go test -race ./internal/cards/` — PASS.
- [ ] **Step 5: Commit** `feat(cards): body, palette and attack kind heuristics for the arena`.

### Task 5: Live fight simulation (`internal/arenas/live`)

**Files:**
- Create: `internal/arenas/live/fight.go` (types, Join/Leave/Input/Step), `boss.go` (patterns, telegraphs), `snapshot.go`, `vec.go`, `tuning.go` (constants)
- Test: `internal/arenas/live/fight_test.go`

**Interfaces:**
- Consumes: Task 4 `AttackKind`, `BodyOf`, `PaletteOf`; `cards.ComputeStats`.
- Produces:
  - `type Fighter struct { PlayerID, Name string; Card *cards.Card; Level int64; IV float64; Rarity, Buffs int }`
  - `type Options struct { Seed int64; Practice bool }`
  - `func NewFight(boss Fighter, opts Options) *Fight`
  - `func (f *Fight) Join(p Fighter) (id int, rejoined bool)` — keyed by `PlayerID`; a rejoin keeps health, cooldowns and damage.
  - `func (f *Fight) Leave(playerID string)` — removes the body; damage dealt stays counted.
  - `type Input struct { T string; X, Y, FX, FY float64; I, Seq int }` (`T`: `mv|sk|roll|sem`); `func (f *Fight) Input(playerID string, in Input)`
  - `func (f *Fight) Step(dt float64)`
  - `func (f *Fight) Snapshot(viewer string) []byte` — JSON, short keys as the prototype's, positions rounded to 0.1 px; includes the events since the previous `Step` (cleared by the next `Step`, not by `Snapshot`).
  - `func (f *Fight) Welcome(playerID string) []byte` (protocol `"v":1`, world, pillars, the player's skills, speed, roster, `rollCd`, `semFull`) and `func (f *Fight) Roster() []byte`.
  - `func (f *Fight) DamageSince() map[string]int` — damage per player since the last call (used by milestone 3).
  - `func (f *Fight) Players() int`.

- [ ] **Step 1: Write the failing tests** (seeded, stepping at 1/20 s):
  - `TestJoinUsesCardStats` — a Ruby at level 37, IV 82.5, rarity 3: player max health equals `cards.ComputeStats(def,37,82.5,3,0).Health`.
  - `TestTelegraphHitsOnlyInside` — force a circle telegraph on player A, B outside; step until it resolves: A loses health/aura, B does not.
  - `TestRollDodges` — same, A rolls on the tick before it resolves: A takes nothing.
  - `TestKnockoutRespawn` — A's health to 0: down for 6 s (no inputs accepted), then back at 60 % health.
  - `TestChargeHitsOncePerPlayer` — a boss charge through A: A hurt exactly once.
  - `TestSkillCooldownEnforced` — two `sk` inputs 0.1 s apart: one hit event.
  - `TestInputsSanitised` — `mv` with `X: NaN`, `X: 1e9`, skill index 99: no panic, position finite, travel per second ≤ the card's speed + 1 px.
  - `TestRejoinKeepsState` — damage dealt and cooldowns survive `Leave`+`Join`.
  - `TestPracticePoolGrowsOnFirstDamage` — 3 players join, only 1 hits: max health 9000; a 2nd hits: 14000; it never shrinks after `Leave`.
  - `TestPracticeRoundCycles` — boss health to 0 → phase `won` → after 8 s a new round at full health with a (possibly) different Grimm.
  - `TestSnapshotThrottlesFarPlayersInBigFights` — 30 players, viewer far from 20 of them: those 20 appear in 1 of 4 consecutive snapshots; with 10 players every snapshot has everyone.
  - `TestDamageSince` — reports and resets.
- [ ] **Step 2: Run** `go test ./internal/arenas/live/` — FAIL.
- [ ] **Step 3: Port `cmd/arenaproto/sim.go`.** Keep its rules and constants (`tuning.go`), replace its int player ids by `PlayerID` strings at the API, its global `rand` by the seeded `*rand.Rand`, its level-20 stats by the `Fighter`'s. Non-finite or out-of-range inputs are dropped; direction vectors are normalised to length ≤ 1.
- [ ] **Step 4: Run** `go test -race ./internal/arenas/live/` and `go vet` — PASS.
- [ ] **Step 5: Commit** `feat(arenas): live fight simulation for the arena Activity`.

### Task 6: Fight hub, websocket and practice rooms

**Files:**
- Create: `internal/arenas/live/hub.go`, `internal/arenas/live/store.go` (DB store)
- Modify: `web/routes.go` (mount the hub when the `game` module runs here — until Task 8 lands, always)
- Test: `internal/arenas/live/hub_test.go`

**Interfaces:**
- Consumes: Task 5 `Fight`; Task 1 `RequireProxy`; Task 2 `session.SessionID`.
- Produces:
  - `type Store interface { Fighter(ctx context.Context, playerID string) (Fighter, error); SessionPlayer(ctx context.Context, sessionID string) (string, error) }` and `func NewDBStore(db *models.DB) Store`; `var ErrNoSelectedCard`.
  - `func NewHub(store Store, opts HubOptions) *Hub`; `type HubOptions struct { IdleStop time.Duration /* 60 s */; Logger *slog.Logger }`.
  - `func (h *Hub) Handler() http.Handler` — serves `GET /apis/arena/ws?session=…&room=<instance id>&mode=practice`.
  - `func (h *Hub) Stop()`.
  - Close codes: 4001 replaced by a newer connection, 4003 no selected card (reason `no_card`), 4004 bad session.

- [ ] **Step 1: Write the failing tests** with an in-memory `Store` and `httptest.Server`:
  - `TestTwoPlayersShareARoom` — two clients, same room: each receives `welcome`, then snapshots containing both players.
  - `TestRoomsAreSeparate` — room `a` and room `b` never see each other.
  - `TestSecondConnectionReplacesFirst` — same player twice: first socket closed with 4001; the fight has 1 player.
  - `TestNoSelectedCardRefused` — store returns `ErrNoSelectedCard` → close 4003 `no_card`.
  - `TestBadSessionRefused` → 4004.
  - `TestIdleRoomStops` — `IdleStop: 50ms`, last client leaves: the room's goroutine exits (hub room count 0).
- [ ] **Step 2: Run** `go test ./internal/arenas/live/ -run Hub` — FAIL.
- [ ] **Step 3: Implement.** One goroutine per room ticking at 20 Hz: `Step`, then per client `Snapshot(viewer)`, non-blocking send (drop on a full buffer of 64). Inputs are applied under the room's mutex. Every 30 s log `room`, `players`, `bytes_per_tick`. The DB store loads the player with `models.WithSelectedCard` and fills `Fighter` from the card row (`Level`, `IndividualValue`, `Rarity`, `Buffs`, `CardType` → `cards.Cards`); practice bosses come from a random `cards.Cards` Grimm with attacks. Mount: `mux.Handle("GET /apis/arena/ws", activity.RequireProxy(cfg)(hub.Handler()))`.
- [ ] **Step 4: Run** `go test -race ./internal/arenas/live/ ./web/...` — PASS.
- [ ] **Step 5: Commit** `feat(arenas): websocket hub with practice rooms`.

### Task 7: Arena client in www

**Files:**
- Create: `www/src/lib/arena/net.ts` (socket, reconnect), `predict.ts` (prediction/reconcile/interpolation), `input.ts` (keyboard, mouse, touch joystick), `sprites.ts` (templates, `applyBody`, Grimm drawing), `draw.ts` (world, telegraphs, effects, camera), `Arena.svelte` (canvas + HUD)
- Modify: `www/src/routes/activity/+page.svelte` (mount `Arena` after login)
- Delete: `cmd/arenaproto/` (use `git rm -r`), and its `go.mod` direct requirements if now unused (`go mod tidy`)

**Interfaces:**
- Consumes: Task 3 `connectActivity`; Task 6 protocol (same messages as the prototype plus `"v":1`).
- Produces: `<Arena session={ActivitySession} />`.

- [ ] **Step 1: Port `cmd/arenaproto/static/game.js` and `index.html`** into the modules above as TypeScript, behaviour unchanged, minus the lobby (the card is the selected one). Card art from `/cdn/cards/<id>/…`. HUD in Svelte with the prototype's CSS, including its phone block (`@media (max-height: 520px), (pointer: coarse)`).
- [ ] **Step 2: Reconnect:** on close other than 4001/4003/4004, show "reconnecting…" and retry after 0.5, 1, 2, 4, 8 s (cap 8 s); a `welcome` with a different `v` reloads the page. 4001 → "you opened the arena elsewhere"; 4003 → "select a card with /select, then reopen".
- [ ] **Step 3: Verify the build:** `npm run check && npm run build` clean; `go build ./... && go mod tidy` with no diff beyond the removals.
- [ ] **Step 4: Verify play (owner):** through the Funnel, two Discord accounts in one channel launch the Activity: both see each other move, the boss telegraphs and hits, a round can be won; on a phone the joystick and buttons work; restarting the bot shows "reconnecting…" then resumes in a new round.
- [ ] **Step 5: Commit** `feat(www): arena client in the Activity; remove the prototype`.

### Task 8: Modules flag: the game hub inside the bot or alone

**Files:**
- Create: `internal/app/modules.go` (`type Modules map[string]bool`, `func ParseModules(s string) (Modules, error)`, `func (m Modules) Has(name string) bool`)
- Modify: `internal/app/app.go`, `internal/app/start.go`, `internal/app/options.go`, `cmd/bot/main.go`, `web/routes.go`
- Create: `internal/arenas/live/server.go` (standalone listener)
- Test: `internal/app/modules_test.go`

**Interfaces:**
- Consumes: Task 6 `NewHub`, `Handler`, `Stop`.
- Produces: `func NewStandaloneServer(addr string, hub *Hub, cfg *env.Config) *http.Server` (routes `/apis/arena/ws` behind `RequireProxy`, plus `GET /healthz`); `web.WithHub(h *live.Hub)` option mounting the hub on the web mux.

- [ ] **Step 1: Write the failing tests:** `TestParseModulesDefault` (`"bot,web,game"` → all three); `TestParseModulesGameOnly` (`"game"` → only `game`); `TestParseModulesUnknown` (`"bot,nope"` → error naming `nope`); `TestParseModulesEmpty` (`""` → error); `TestStandaloneServesArena` (`NewStandaloneServer` over httptest: `/healthz` 200, `/apis/arena/ws` upgrades with a dev-mode config).
- [ ] **Step 2: Run** — FAIL.
- [ ] **Step 3: Implement.** `cmd/bot` gains a flag `-modules` (default `bot,web,game`), parsed with `ParseModules` (exit 1 on error) and passed with `app.WithModules(m)`. `bot` gates the gateway, commands, engines, River workers and job client start; `web` gates the web app; `game` creates the hub (`NewDBStore(db)`). `game` with `web` → `web.WithHub`; `game` without `web` → `NewStandaloneServer(":"+cfg.Web.Port, …)`. Migrations and card loading run in every mode. Without `bot`, nothing opens the gateway, and the River client is not started.
- [ ] **Step 4: Verify:** `go test ./internal/... ./web/...` PASS. Locally, `go run ./cmd/bot -modules game` logs `game hub listening`, answers `GET /healthz` 200, and opens no gateway (no "bot ready" log). Without `-modules` it behaves as before (bot, site and practice fights all work).
- [ ] **Step 5: Commit** `feat(app): -modules flag; run the arena hub in the bot or alone`.

---

**Order and parallelism:** 1 → 2 → 3 (milestone 1, then the owner tests in Discord). 4 can run in parallel with 1–3. 5 needs 4; 6 needs 1, 2, 5; 7 needs 3 and 6; 8 needs 6. At most two agents at once.

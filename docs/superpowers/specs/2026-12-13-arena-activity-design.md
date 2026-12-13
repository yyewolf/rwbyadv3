# Arena Activity: design

Date: 2026-12-13
Status: draft for the owner's review. Builds on the arenas of
`2026-12-13-grimm-arenas-missions-design.md` and the local prototype `cmd/arenaproto` (branch
`spike/arena-activity`).

## Intent

Arena fights played with Discord buttons are clunky and not reactive: one message per turn, no
sense of fighting together. v1/v2 felt different. The owner wants the web side of the game to move
into **Discord Activities** (the embedded app that opens inside a channel), starting with the
arena: a top-down 2D, RPG-style raid where every player walks around freely, dodges the boss's
telegraphed attacks and hits it with their card's skills, in real time, together.

The prototype proved the feel ("that's what I pictured"). This design turns it into the real
feature: inside Discord, logged in as the real player, with their real card, against the arena the
bot spawned, paying the loot the arenas already pay.

## Goals

1. **Launch from Discord:** the arena message's **Join** button opens the Activity in that channel.
   The app's entry command (the Activities "Launch" command) opens it too.
2. **Real identity and card:** the player is who Discord says they are; they fight with their
   selected card at its real level, IV and rarity.
3. **One shared fight per arena:** everyone in the guild who opens the Activity while an arena runs
   fights the same boss, whichever channel or Activity instance they opened it from.
4. **The boss fights back:** telegraphed patterns per Grimm body (beast, flyer, giant), a roll that
   dodges, knockouts with respawn, enrage at low health (all as in the prototype).
5. **Same rewards:** damage feeds the arena's pool; the win at an empty pool or the loss at the
   deadline goes through the existing `payLootTx` and shares.
6. **Desktop and phone:** the prototype's touch layout carries over; Discord's mobile client is a
   first-class target.
7. **Secure enough for loot:** the server is authoritative for all damage and movement; a client
   only sends inputs.

## Non-goals (this round)

- Solo `/grimm fight` and dungeons in the Activity. They are the next steps, on the same game
  client and server, in their own designs.
- Market, trades and other web pages as Activities.
- Hand-drawn sprite sheets: the procedural pixel bodies stay, recoloured per character. A sprite
  format that real art can replace later is a goal; the art is not.
- Several game replicas: one process holds the live fights, whether that is the bot or the
  standalone game service. Sharding arenas across replicas (sticky routing by arena) is later.
- Voice, chat or emotes inside the Activity.

## Anti-goals

- A fight a client can cheat: no client-reported damage, positions or cooldowns are trusted.
- A second UI the bot must keep in sync with the chat one: the Discord-chat arena fight goes away.
- Losing a whole arena on a bot restart: the pool, the participants and their damage survive it;
  only the seconds since the last save are lost.
- 3D, or anything that makes the client heavy on a phone.

## Constraints

- **Discord's proxy:** the Activity is served at `<app id>.discordsays.com` through URL mappings.
  The page may load nothing from outside the mapped origins (Discord's CSP): no Google Fonts, no
  CDN. Websockets go through the same proxy.
- **No cookies in the iframe:** auth is a bearer token held in memory by the page.
- **Proxy signatures:** every proxied request carries `X-Signature-Ed25519`,
  `X-Signature-Timestamp` and `X-Discord-Proxy-Payload` (base64 JSON with `created_at`,
  `expires_at` and the user's context), signed with the application's public key. Discord's docs
  disagree on the signature's encoding (base64 in the JS sample, hex in the Python one): accept
  both, then pin the one real requests use.
- **Stack:** Go bot with the web server inside it (`web/`), SvelteKit `www` built into the binary,
  ant ORM, goose migrations, River jobs. disgo v0.20.0 has `LaunchActivity` on component
  interactions.
- **Deploys:** trunk on `main`, rc → beta (preprod). Never prod without the owner.
- **Discord apps:** each environment has its own application, all with Activities enabled by the
  owner: the **dev** app below, the **preprod** app (URL mapping `/` → `rwby-preprod.yewolf.fr`,
  its own client id, secret and public key in preprod's secrets), and later a prod app. Preprod
  can therefore switch the Join button to the Activity with no gating.
- **Local testing:** Tailscale Funnel exposes a dev machine (`https://home2.goby-beaufort.ts.net`)
  to a separate **test application** (id `1233105329563238540`) whose URL mapping points at it.
  Credentials live in the gitignored `.env`.

## Approaches

**Where the fight runs**

- **A. A module of the monolith, in the bot process by default (chosen).** A live-fight loop per
  active arena, beside the arena rows, spawn, deadline and loot code. Nothing new to deploy today;
  fits the single instance. A restart drops the live fight, but its state is saved every few
  seconds and clients reconnect. The owner asked that the same module can also run **as a separate
  service** when needed, from the same binary (§4a).
- **B. A separate game service only.** Survives bot restarts, scales alone, but needs its own
  deploy, Flux app and a channel to the bot from day one. Covered by A's standalone mode when it is
  actually needed.

**How the client draws**

- **A. Plain canvas, ported from the prototype (chosen).** Works today, phones included; the code
  moves into the SvelteKit app nearly unchanged. PixiJS waits for a real performance problem.
- **B. PixiJS from the start.** Smoother effects and headroom, but a rewrite of rendering that works
  before anyone has playtested it.

The owner was offered both choices with A+A recommended and moved on to setting up the test app;
A+A is recorded as the decision; the owner then asked for A's module to be able to run as a
separate service, recorded in §4a.

## Design

### 1. Activity shell (www)

- A new route `www/src/routes/activity/` (the URL mapping's root serves the www build; the Activity
  opens `/activity`). It owns the Discord handshake and then mounts the game.
- `@discord/embedded-app-sdk`, bundled. Flow: `new DiscordSDK(clientId)` → `ready()` →
  `commands.authorize({ client_id, response_type: "code", prompt: "none", scope: ["identify"] })`
  → `POST /apis/activity/token { code }` → `{ access_token, session }` →
  `commands.authenticate({ access_token })`.
- The page keeps `session` in memory and sends it as `Authorization: Bearer <session>` on API
  calls and as a query parameter on the websocket (browsers can't set websocket headers).
- The Pixelify Sans font is self-hosted in `www/static` (Google Fonts is blocked in the iframe).
- Outside Discord (no `frame_id` query parameter), the route shows "open this from Discord", except
  in dev mode, where a `?dev=<player id>` login lets the owner test in a plain browser.

### 2. Auth (web)

- `POST /apis/activity/token`: exchanges the code with Discord (client id and secret from
  `DISCORD_APP_CLIENT_ID`/`_SECRET`, no `redirect_uri`), reads `/users/@me`, and creates a session
  row exactly like the web login does (`models.Cookie`). Returns Discord's access token (the SDK's
  `authenticate` needs it) and our session id. The player must exist (they have played the bot);
  otherwise a clear error the page shows.
- The auth middleware accepts `Authorization: Bearer <session id>` as well as the `session` cookie,
  so existing API routes work from the Activity.
- **Proxy signature check:** a middleware on `/apis/activity/*` and the arena websocket verifies
  the three proxy headers against `DISCORD_APP_PUBLIC_KEY` (new config, hex), checks
  `created_at` equals the timestamp header and `expires_at` is in the future, and answers 401
  otherwise. Skipped in dev mode when the key is empty, so the local browser test works.
- **OAuth redirect:** the portal needs a placeholder redirect `https://127.0.0.1` (Discord's own
  guide does this); no real redirect happens.

### 3. Which arena a player joins

- The SDK exposes `instanceId`, `guildId` and `channelId`. On connect, the server calls
  `GET /applications/{app}/activity-instances/{instance}` with the bot token and checks the
  instance is live and the player is among its `users`. The instance's `location.guild_id` picks
  the guild's **active arena**; there is at most one per guild.
- Every instance of the guild joins the same live fight: the fight is keyed by arena id, not
  instance id.
- No active arena: the page shows the time until the next one is possible (cooldown) and a
  **practice** button: the same fight against a training Grimm, no rewards, no records. It doubles
  as the playtest mode.

### 4. Live fight server (`internal/arenas/live`)

The prototype's `sim.go` moves here, cleaned up, with tests. Shape:

- `type Fight` — one per active arena (or practice room): players, boss, telegraphs, events. Pure
  simulation, no I/O, stepped at 20 Hz: `Step(dt)`, `Input(playerID, msg)`, `Snapshot()`.
  Deterministic given its inputs and a seed, so the rules are unit-testable.
- `type Hub` — owns the running fights (map arena id → fight + its goroutine and clients), starts a
  fight on the first connection, stops it when the arena ends or nobody is connected for a minute.
- **Protocol:** as the prototype — JSON over websocket, `welcome`, `roster`, snapshots at 20 Hz
  with the input sequence echo, client prediction and reconciliation, other players interpolated.
  A `v` protocol version in `welcome`; a mismatch reloads the page.
- **One connection per player and fight:** a second tab replaces the first.
- **Real cards:** the player's selected card, its `ComputeStats(def, level, iv, rarity, …)`; skills
  from its attacks (kind: melee, ranged or dash, from the card data, §6); the semblance from its
  semblance. No selected card → the page asks to pick one with `/select` (no in-Activity picker
  this round).
- **Boss:** `ComputeStats` of the arena's `BossType` at `BossLevel`; patterns by body; enrage below
  30% of the pool.
- **Health pool:** the boss's health *is* the arena's pool: `MaxHealth − DamageDealt`.
  `MaxHealth` grows by a per-player amount the first time each distinct player joins and never
  shrinks (no exploiting by leaving). The pool's units change from the chat fights' (1500 + 400 per
  player) to the Activity's damage scale; the constants are tuned in playtests, starting from the
  prototype's 9000 + 5000 per extra player.
- **No per-fight timer:** the arena's `EndsAt` (15 minutes) is the clock, shown on the boss bar.
- **Knockouts:** 6 s down, respawn at 60% health, as in the prototype. Knockouts cost nothing else.

### 4a. Running inside the bot or as its own service

The app is a modular monolith (`app.New` with options such as `WithWeb`). The arena game becomes
one more module, so the same binary runs it either way:

- **`-modules` flag** of `cmd/bot` (comma-separated, default `bot,web,game`; the owner chose a flag over an env var): `bot` opens the gateway,
  registers commands and River workers; `web` serves the site and API; `game` runs the live-fight
  hub. Today's deploy keeps the default. A separate game service is the same image with
  `-modules game`, its own Deployment and an ingress rule sending `/apis/arena/` to it.
- **The hub's dependencies are an interface, not `deps.Deps`:** the database (`*models.DB`) and a
  small `Discord` port: look up an Activity instance, edit the arena message, post the result.
  Both modes back the port with a disgo REST client from the bot token; neither needs the gateway.
- **Routes:** the hub exposes an `http.Handler` for `/apis/arena/ws` (and `/apis/arena/state`).
  With `web` in the same process it mounts on the web mux; with `game` alone it serves its own
  listener on `WEB_PORT`, with the same proxy-signature and bearer-session middlewares (sessions
  are rows in the shared database, so a token from the web module works in the game service).
- **Coupling that crosses modules goes through the database:** the deadline job (bot module)
  marks the arena lost; the hub notices at its next flush. The hub's win pays loot in its own
  transaction (`payLootTx`, plain DB code). The message refresh debouncer runs in whichever
  process calls it, through the Discord port. No in-memory call between bot and game.
- **Jobs:** River workers stay in the bot module; the game module never starts a job client
  (it may insert jobs, which only needs the DB).
- Tests run the hub with an in-memory fake of the Discord port.

### 5. Persistence and rewards

- **Participation record:** a player's first connection to an arena creates their `PveFight` row
  (`Kind = arena`, `ArenaID`, `CardID`, `Status = active`), as joining does today, minus the
  turn-based engine (`Fighters`, `Seed`, `Choices` stay empty). `BossDamage` holds their damage.
  This keeps `Shares`, `payLootTx` and `giveArenaXPTx` unchanged.
- **Flush:** every 3 s, and when the pool empties, the hub writes each player's new damage with
  `ant.Inc` on `PveFight.BossDamage` and on `Arena.DamageDealt` (plus a `MaxHealth` raise when
  players joined), in one transaction that takes the arena row's lock, like `onBossDamage`.
- **Win:** the flush that empties the pool sets `Status = won` and calls `payLootTx` in the same
  transaction; the fight shows the victory screen with each share, then closes.
- **Loss:** the existing deadline job ends the arena; the hub sees the status change at its next
  flush, shows the defeat screen and closes.
- **Restart:** on startup nothing runs; the first reconnect rebuilds the fight from the arena row
  (pool) and the `PveFight` rows (who joined). Positions and cooldowns reset. The client retries the
  websocket with backoff and shows "reconnecting".
- **Message refresh:** each flush calls `ScheduleRefresh`, so the arena message's bar moves.

### 6. Card data

`cards.Attack` gains an optional `kind: melee | ranged | dash`; `cards.Card` gains an optional
`look: { body, palette }` (body: `light | heavy | caster | ranged` for characters,
`beast | flyer | giant` for Grimm; palette: four hex colours, hair/outfit/accent/skin). Missing
values fall back to the prototype's heuristics (`classify`, `charBody`, `grimmBody`,
`computePalette`), which move to `internal/cards`. A one-off script writes the guessed values into
the cards YAML (cards submodule) so the owner can correct them by hand.

### 7. Discord side

- The arena message's **Join** button answers with `LaunchActivity()` instead of starting a chat
  fight. The chat arena fight code path is removed (`arenas.Join`'s engine start, its renders).
- The Activities entry command stays Discord's default "Launch".
- The arena message keeps its embed and health bar; its text tells players the fight happens in
  the Activity.
- On win/loss, the bot posts the result (top shares) in the arena's channel as today.

### 8. Client (ported prototype)

`static/game.js` becomes TypeScript modules under `www/src/lib/arena/` (net, prediction, input,
sprites, draw, HUD in Svelte). The canvas renderer, sprite templates, camera, telegraph drawing
and touch controls carry over. Card art comes from the existing `/cdn` routes, not the prototype's
`/img`. The lobby's card grid goes away (the card is the selected one); the HUD stays.

## Milestones (each lands on preprod)

1. **Shell:** Activity route, SDK handshake, token exchange, bearer sessions, proxy signature
   check; the page greets the logged-in player inside Discord via the Funnel test app.
2. **Practice:** the live fight server and the ported client, in practice mode, with real cards;
   several people in one channel play together.
3. **Arenas:** Join launches the Activity, instance → guild → arena, pool and damage persisted,
   win/loss loot, chat arena fight removed.
4. **Card data and polish:** `kind`/`look` in the cards YAML, balance from playtests, what the
   owner flags.

## Calls made after the builder check

Marked as the designer's calls; the owner can overturn any of them.

- **Entry rules:** the first connection to an arena applies today's `arenas.Join` checks (arena
  active and before `EndsAt`, a selected card, the PvE engine ready). "Already joined" no longer
  refuses: it reconnects to the player's existing row. No cost, no level gate.
- **No player cap (owner's decision):** anyone in the guild can join, however many. To keep that
  cheap, snapshots stay compact (short keys, rounded positions, only what changed for players
  further than a screen away is sent at a lower rate once a fight passes ~24 players), and the
  server logs fight size and snapshot bytes so playtests show where it starts to hurt. Alts can't
  farm: each joiner makes the pool bigger, and shares already need 2% of the pool.
- **Pool growth:** `MaxHealth` grows the first time a player *deals damage*, not on connection, so
  idle tabs don't inflate it.
- **Who ends an arena:** every flush runs under the arena row lock and re-checks `Status`, as
  `onBossDamage` does; damage that lands after the end is dropped. The deadline job stays the only
  one that marks a loss. The hub also stops accepting damage once `EndsAt` has passed, so a late
  job never lets the fight run on. `payLootTx` runs only on the transition to `won`, which the
  lock makes happen once.
- **Pool units:** the spawn owns `MaxHealth`. `arenas.MaxHealth` and its constants change to the
  Activity scale (milestone 3), and the arena message renders whatever the row says. Arenas spawned
  before the deploy keep their values; they last at most 15 minutes.
- **Cut-over:** arena fights already running in chat at deploy time count their `BossDamage` for
  shares as usual; their chat fight simply stops responding. If that player opens the Activity,
  their existing row is reused.
- **Standalone mode, scope:** this work builds and tests the `-modules` flag, the Discord port and
  the standalone listener, and runs `-modules game` locally in a test. The Flux app and the ingress
  rule for a separate service are left for when the owner needs it.
- **Card data:** the one-off script commits `kind`/`look` to the cards submodule (pushed first, as
  usual); the heuristics stay as the fallback.

## Left to the builder

- Exact file layout inside `internal/arenas/live` and `www/src/lib/arena/`, and the TypeScript
  port's module split.
- Flush interval (3 s is a starting point), idle-stop delay, reconnect backoff.
- How the dev-mode login is guarded (dev mode only, never in prod builds).
- Tuning constants: carried over from the prototype, then tuned in playtests.

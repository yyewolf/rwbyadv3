# Refactor roadmap

State as of 2026-12-13. `refactor` was fast-forwarded into `main` and released as `2.0.0-rc.1`.
Phases 2 to 4 and the loose ends are done on `main`; what's left needs a person (smoke tests in
Discord, card balance) or is marked "Later".
Work now happens on `main` directly.

## Already done on `refactor`

- **Infra:** Temporal + RabbitMQ → River + in-process event bus (single replica). ent/atlas → ant +
  goose, migrations run at startup, atlas-made DBs are adopted by `baseline()`. Go 1.27.
- **Code shape:** logrus → slog, echo → huma on `net/http`, `interfaces.App` → `deps.Deps`, all
  commands on middleware + struct builders, `internal/utils` dissolved, stray deps dropped.
- **Duel engine (all 8 plan tasks):** card format with attacks/Aura/semblance, `ComputeStats`,
  rules engine, status effects, Starlark scripts, startup check, `cmd/duelsim`, sample cards.
  `card_stats` table dropped.
- **Design system:** imported under `design/`, npm workspaces, `www` loads tokens and rarity helpers.

## Phase 1: land the refactor on `main`

Everything else should branch from `main` after this, so `refactor` stops growing.

- [x] Fast-forward `main` of the `cards` (`duel-engine`) and `dungeons` (`refactor`) submodules
      onto the commits `refactor` points to (local; pushed in 1b).
- [x] Rebase `feat/import-characters` (1 commit, off `1d97b16`) onto `refactor`, or leave it for
      Phase 3. Landed in Phase 3 with the roster port.

### 1a. Preprod in the homelab

Preprod is the beta channel: it follows every `X.Y.Z-rc.N` and runs the bot in `Preprod` mode at
`https://rwby-preprod.yewolf.fr`. Manifests are on the infra branch `feat/rwbyadv3-preprod`
(`flux/apps/rwbyadv3-preprod`, `flux/platform/postgres/applications/rwbyadv3-preprod`).

- [x] Postgres database and role, generated password in SOPS, ESO PushSecret into the namespace.
- [x] Flux app: OCIRepository on `>=0.0.0-0`, HelmRelease, HTTPRoute via the chart, network policy.
- [x] GHCR chart and image are public, so no pull secret.
- [x] Data: preprod starts empty. No real v3 database exists, so there is no migration to test.
- [x] Create a separate Discord application for preprod, plus a test guild.
- [x] Fill `flux/apps/rwbyadv3-preprod/secret-sops.yaml`. top.gg uses a v1 (signed) webhook.
- [x] Merge the infra branch **after** 1b's merge: GHCR already holds `1.1.0-rc.1` from the old
      stack, and preprod would deploy it into the empty database first.

### 1b. Merge

- [x] Push `main` of the `cards` and `dungeons` submodules (fast-forwarded locally).
- [x] Fast-forward `main` to `refactor` and push: CI tagged `2.0.0-rc.1`.
- [x] Merge the infra branch `feat/rwbyadv3-preprod`.
- [ ] The first rc lands on preprod: migrations apply on the empty DB, River tables created, bot
      online, web pages load, Docker build with the workspace `www` stage works.
- [ ] Smoke-test the bot in the test guild: `/begin`, daily, boxes, market, trade, dungeons.
- [x] Clean-up: delete `refactor-huma` (already contained in `refactor`), tick the boxes in
      `docs/superpowers/plans/2026-12-13-duel-engine.md`, fix the stale RabbitMQ wording in
      `internal/events/bus.go`.
- [x] Remove `baseline()` in `internal/models/db.go`: it adopts atlas-made databases, and none
      exist.

## Phase 2: web onto the design system (own branch)

- [x] Migrate pages in order: landing → market → trade → dungeons shell.
- [x] Drop `basecoat-css` once no page uses it.
- [x] Judge it visually (Playwright screenshots), against v1 art. `npm run shots -w www` renders
      every page from API fixtures into `www/scripts/shots/`.
- [x] Design-system follow-ups from `design/IMPROVEMENT-BRIEF.md` as they come up: Modal focus
      trap, Tabs `aria-controls`, rest-props pass.

## Phase 3: duels in the game (own branch, needs a spec)

The engine's non-goals are this phase's scope.

- [x] `/duel` command: challenge, Discord buttons and embeds that render engine events.
- [x] Fight persistence and resume after restart (script state is already plain values).
- [x] Rewards / XP.
- [x] Port v2 characters into the new card format (`feat/import-characters`), balance with
      `duelsim matrix`. 184 cards (`scripts/port_attacks.py`, semblances can be plain YAML); every
      v2 semblance behaves as in v2 (stat changes are YAML effects, the damage-taken ones are
      scripts). The matrix outliers are listed in `cards/PORT_REPORT.md` for the owner to balance.
- [x] Grimm/PvE and arenas: the 11 v2 Grimm are cards (`scripts/port_grimm.py`); `/grimm fight`
      plays one against a greedy AI (`internal/duel/ai`, `internal/pve`); arenas are server raids
      where each participant's own fight feeds one shared pool (`internal/arenas`).
- [x] Duel Activity (`feat/duel-activity`): duels play in the Discord Activity with a clash
      (simultaneous pick, rock-paper-scissors bonus) and spectators.
  - [ ] Tune the clash card types: dash is rare, so ranged dominates melee/ranged cards.
  - [ ] Owner to confirm the clash defaults (no first strike, +10 % bonus).
  - [ ] Move `/grimm` to the Activity.
- [x] Trades in the Activity (`feat/trading`): `/trades start` opens the Activity (editor, offer
      view, inbox), offers DM an **Open offer** button, 7-day lazy expiry, 5 open offers, one per
      pair, no tax, validation at accept. The browser trade page is gone.
  - [ ] Live inbox refresh (polling) if players ask.

## Phase 4: feature parity with v2

- [x] Inventory tools: `/compare`, `/remove`, `/balance`, `/favorite`, `/inventory` filters,
      `latest` as a card reference (`/info` already existed).
- [x] Shop (trades already existed): `/shop` sells XP boosts, boxes, box exchanges, backpack
      slots, and special boxes for gold stars.
- [x] Guild config (`/config channel|toggle`), `/admin` (gated by `ADMIN_IDS`), `/stats`,
      `/invite`. The announcement channel is stored, but nothing posts to it yet.

Missions and hunts:

- [x] `/mission start` (1h) and `/hunt start` (4h, riskier), one of each per player, card
      unavailable for the duration (`internal/commands/missions`).
- [x] End jobs through River, restart-safe, rewards in one transaction, DM through the
      `missions` notification category.
- [x] `/mission status` with remaining time.
- [x] v2-style mission flavours, and hunts take Grimm (missions take characters). Grimm come from
      Grimm boxes; every player gets one starter Grimm box.

## Loose ends (pick up whenever)

- [x] Special/limited boxes are openable but never granted (`internal/lootbox/utils.go`).
- [x] Gold stars on player level-up (`internal/notifications/playerLevelUp.go`).
- [x] Notification opt-out / DM checks (`internal/notifications/*`).
- [x] Max dungeons hardcoded to 3 (`internal/models/player.go`).
- [x] README and `docs/` are empty.

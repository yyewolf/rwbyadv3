# Refactor roadmap

State as of 2026-12-13. Branch `refactor` is 75 commits ahead of `main` (38 of them not pushed).
`go build`, `go vet` and `go test ./...` pass.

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

- [ ] Merge the `duel-engine` branch of the `cards` submodule (rwbyadv3-data) so the pointer
      resolves in CI. Fast-forwarded locally, push pending. Same for `dungeons` (`refactor` → `main`).
- [ ] Rebase `feat/import-characters` (1 commit, off `1d97b16`) onto `refactor`, or leave it for
      Phase 3.

### 1a. Preprod in the homelab (before the merge)

Nothing in `~/workspace/infra` deploys rwbyadv3 yet. Preprod is the beta channel: it follows every
`X.Y.Z-rc.N` and runs the bot in `Preprod` mode. Same layout as `flux/apps/k7`.

- [ ] Separate Discord application and bot token for preprod, plus a test guild.
- [ ] Postgres: `flux/platform/postgres/applications/rwbyadv3-preprod` (database, role, SOPS
      credentials, ESO PushSecret into the app namespace).
- [ ] App: `flux/apps/rwbyadv3-preprod` with an OCIRepository on the GHCR chart following
      semver `>=0.0.0-0`, a HelmRelease (`replicaCount: 1`), `secret-sops.yaml` (Discord, top.gg,
      GitHub), ingress for the web, network policy, `ks.yaml`.
- [ ] GHCR: chart and images readable by the cluster (public package or a pull secret).
- [x] Data: preprod starts empty. No real v3 database exists, so there is no migration to test.

### 1b. Merge

- [ ] Push `refactor`, open the PR into `main`, CI green.
- [ ] The first rc lands on preprod: migrations apply on the empty DB, River tables created, bot
      online, web pages load, Docker build with the workspace `www` stage works.
- [ ] Smoke-test the bot in the test guild: `/begin`, daily, boxes, market, trade, dungeons.
- [x] Clean-up: delete `refactor-huma` (already contained in `refactor`), tick the boxes in
      `docs/superpowers/plans/2026-12-13-duel-engine.md`, fix the stale RabbitMQ wording in
      `internal/events/bus.go`.
- [x] Remove `baseline()` in `internal/models/db.go`: it adopts atlas-made databases, and none
      exist.

## Phase 2: web onto the design system (own branch)

- [ ] Migrate pages in order: landing → market → trade → dungeons shell.
- [ ] Drop `basecoat-css` once no page uses it.
- [ ] Judge it visually (Playwright screenshots), against v1 art.
- [ ] Design-system follow-ups from `design/IMPROVEMENT-BRIEF.md` as they come up: Modal focus
      trap, Tabs `aria-controls`, rest-props pass.

## Phase 3: duels in the game (own branch, needs a spec)

The engine's non-goals are this phase's scope.

- [ ] `/duel` command: challenge, Discord buttons and embeds that render engine events.
- [ ] Fight persistence and resume after restart (script state is already plain values).
- [ ] Rewards / XP.
- [ ] Port v2 characters into the new card format (`feat/import-characters`), balance with
      `duelsim matrix`.
- [ ] Later: Grimm/PvE, arenas.

## Phase 4: feature parity with v2

Suggested order: inventory tools (`/info`, `/compare`, `/remove`, `/balance`, filters, favorites)
→ trade/shop → missions/hunts → guild config, `/admin`, `/stats`.

## Loose ends (pick up whenever)

- [ ] Special/limited boxes are openable but never granted (`internal/lootbox/utils.go`).
- [ ] Gold stars on player level-up (`internal/notifications/playerLevelUp.go`).
- [ ] Notification opt-out / DM checks (`internal/notifications/*`).
- [ ] Max dungeons hardcoded to 3 (`internal/models/player.go`).
- [ ] README and `docs/` are empty.

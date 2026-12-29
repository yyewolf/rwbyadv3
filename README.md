<div align="center">

# RWBY Adventures

**A Discord card game set in the world of RWBY.**

[![CI](https://img.shields.io/github/actions/workflow/status/yyewolf/rwbyadv3/ci.yaml?branch=main&label=CI&style=for-the-badge)](https://github.com/yyewolf/rwbyadv3/actions/workflows/ci.yaml)
[![Release](https://img.shields.io/github/v/release/yyewolf/rwbyadv3?include_prereleases&sort=semver&style=for-the-badge)](https://github.com/yyewolf/rwbyadv3/releases)
[![License](https://img.shields.io/github/license/yyewolf/rwbyadv3?style=for-the-badge)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/yyewolf/rwbyadv3?logo=go&logoColor=white&style=for-the-badge)](go.mod)

[![disgo](https://img.shields.io/badge/Discord-disgo-5865F2?logo=discord&logoColor=white&style=for-the-badge)](https://github.com/disgoorg/disgo)
[![SvelteKit](https://img.shields.io/badge/SvelteKit-FF3E00?logo=svelte&logoColor=white&style=for-the-badge)](www)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-4169E1?logo=postgresql&logoColor=white&style=for-the-badge)](internal/models)
[![Helm](https://img.shields.io/badge/Helm-0F1689?logo=helm&logoColor=white&style=for-the-badge)](charts/rwbyadv3)

[Player docs](docs/index.md) · [Developer docs](https://rwbyadventures.com/docs/developer/) · [Roadmap](https://github.com/yyewolf/rwbyadv3/issues?q=is%3Aissue+is%3Aopen+label%3Aroadmap) · [Releases](https://github.com/yyewolf/rwbyadv3/releases) · [Issues](https://github.com/yyewolf/rwbyadv3/issues) · [Design system](design/README.md) · [Helm chart](charts/rwbyadv3)

</div>

---

## About

Players collect characters as cards, open boxes, trade and sell on a web market, send cards on
missions, explore dungeons in the browser, and duel each other with turn-based fights.

This repository holds the bot (Go, [disgo](https://github.com/disgoorg/disgo)), the web pages it
serves (`www/`, SvelteKit), the design system (`design/`), and the card data as a submodule
(`cards/`). The roadmap lives in GitHub issues labelled
[`roadmap`](https://github.com/yyewolf/rwbyadv3/issues?q=is%3Aissue+is%3Aopen+label%3Aroadmap).

## Features

| | |
|---|---|
| 🃏 **Cards** | Collect characters and Grimm, open boxes, pick the card you play with |
| 🛒 **Market** | Trade and sell on a web market with live updates |
| 🗺️ **Missions and dungeons** | Send cards on missions, explore dungeons in the browser |
| ⚔️ **Duels** | Turn-based fights against other players |
| 🎨 **Design system** | Shared tokens and Svelte components for every web surface |

New players: start with the [player documentation](docs/index.md). Contributors: start with the
[developer docs](https://rwbyadventures.com/docs/developer/), whose sources live in
[`www/src/content/docs/developer`](www/src/content/docs/developer).

## Repository layout

| Path | Contents |
|---|---|
| `cmd/bot` | The bot entrypoint |
| `cmd/duelsim` | Card validation and card-vs-card simulation |
| `cmd/migrate` | Migration tooling (`diff`, `check`) |
| `cmd/veterans`, `cmd/cardlook` | Veteran import CLI; `cardlook` guesses arena looks and attack kinds into the card YAML |
| `internal/` | Game logic, models, migrations, background jobs |
| `web/` | HTTP routes served by the bot (API, auth, market, activity, trades...) |
| `www/` | SvelteKit frontend pages |
| `design/` | Design system: `core` (Svelte components), `docs` (style guide) |
| `cards/` | Card data (YAML in `cards/yml`), git submodule |
| `charts/rwbyadv3` | Helm chart |
| `docker/`, `Dockerfile` | Container build |
| `infrastructure/` | `docker-compose.yml` (Postgres, pgAdmin, River UI) |
| `scripts/` | Version derivation and data import scripts |
| `docs/` | Player documentation and roadmap pointer |

## Getting started

1. `git submodule update --init`, then `npm ci` at the root.
2. Copy your settings into `.env` (see `.env.example`), with a Discord application and a Postgres
   database (`task compose` starts one).
3. `task build-www`, then `go run ./cmd/bot`.

Run `task --list` for the other tasks (`task rules` checks the game's rulebooks against their golden files).

## Card tooling

Cards are YAML files in `cards/yml`.

```sh
go run ./cmd/duelsim check    # validate the cards
go run ./cmd/duelsim matrix   # compare every card against every other
```

## Stack

- Postgres only. One pool serves the models, the migrations and the job queue.
- Models: plain structs in [internal/models](internal/models), mapped with [ant](https://github.com/skudra-go/ant).
- Migrations: SQL files in [internal/models/migrations](internal/models/migrations),
  applied by [goose](https://github.com/pressly/goose) at startup. Each instance takes
  a Postgres lock first, so two never migrate at once.
- Background jobs (DMs, level-up rewards, auction ends, cleanups): [River](https://riverqueue.com),
  in the same database. `task compose` starts River UI on port 8080.
- Market live updates go through an in-process event bus, so the bot runs as one replica.

### Changing the schema

1. Change the structs in [internal/models/models.go](internal/models/models.go).
2. Run `task db-migrate name=<what_changed>`. ant compares the models with
   `internal/models/migrations/schema.snapshot.json` and writes the difference as a new SQL file.
3. Review the file and commit it with the updated snapshot.

For a migration written by hand (data changes), run `go run ./cmd/migrate diff --empty <name>`
and start the file with `-- +goose Up`, which goose needs.
`go test ./internal/models` fails when a model changed with no migration. With
`TEST_DATABASE_URL` set to a throwaway database, it also applies the migrations and
checks that the result matches the models.

## Releases and environments

All work lands on `main`, through pull requests (CI: `Go`, `Web`, `Helm`, `Docker build`).

| Step | Trigger | Result |
|---|---|---|
| Release candidate | every push to `main` | tag `X.Y.Z-rc.N` (GitHub pre-release), images and chart published, deployed to **beta** |
| Stable release | merging the **promotion PR** (`promotion` → `main`) | the **Promote** workflow tags the rc of the release cut `X.Y.Z` after the prod approval, retags its images, republishes the chart; deployed to **prod** |

Both post their player notes to the Discord changelog channel of their environment
([tools/announce.py](tools/announce.py)).

The next version comes from the conventional commits since the last stable tag
(`feat` → minor, `type!:` / `BREAKING CHANGE` → major, anything else → patch), see
[scripts/version.sh](scripts/version.sh).

Published artifacts, all sharing the release version:

- `ghcr.io/yyewolf/rwbyadv3:<version>`: the bot (`:beta` and `:latest` follow the channels)
- `oci://ghcr.io/yyewolf/charts/rwbyadv3:<version>`: the Helm chart in [charts/rwbyadv3](charts/rwbyadv3)

Deployment is pull-based: Flux in the infra repo tracks the chart with a semver range,
`>=0.0.0-0` (release candidates included) for beta and `>=0.0.0` (stable only) for prod.
The bot migrates the database itself when it starts.

## Contributing

Contributions are welcome. Open a pull request against `main`. Improvements, feature suggestions
and bug reports are all useful. For major changes, discuss them first in an issue or in
discussions.

## License

BSD 3-Clause, see [LICENSE](LICENSE).

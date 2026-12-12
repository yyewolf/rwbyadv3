# RWBY Adventures

TODO: add explanation here

# Releases and environments

All work lands on `main`, through pull requests (CI: `Go`, `Helm`, `Docker build`).

| Step | Trigger | Result |
|---|---|---|
| Release candidate | every push to `main` | tag `X.Y.Z-rc.N` (GitHub pre-release), images and chart published, deployed to **beta** |
| Stable release | manual run of the **Promote** workflow | the chosen rc (latest by default) is tagged `X.Y.Z`, its images retagged, chart republished, deployed to **prod** |

The next version comes from the conventional commits since the last stable tag
(`feat` → minor, `type!:` / `BREAKING CHANGE` → major, anything else → patch), see
[scripts/version.sh](scripts/version.sh).

Published artifacts, all sharing the release version:

- `ghcr.io/yyewolf/rwbyadv3:<version>`: the bot (`:beta` and `:latest` follow the channels)
- `oci://ghcr.io/yyewolf/charts/rwbyadv3:<version>`: the Helm chart in [charts/rwbyadv3](charts/rwbyadv3)

Deployment is pull-based: Flux in the infra repo tracks the chart with a semver range,
`>=0.0.0-0` (release candidates included) for beta and `>=0.0.0` (stable only) for prod.
The bot migrates the database itself when it starts.

# Stack

- Postgres only. One pool serves the models, the migrations and the job queue.
- Models: plain structs in [internal/models](internal/models), mapped with [ant](https://github.com/skudra-go/ant).
- Migrations: SQL files in [internal/models/migrations](internal/models/migrations),
  applied by [goose](https://github.com/pressly/goose) at startup. Each instance takes
  a Postgres lock first, so two never migrate at once.
- Background jobs (DMs, level-up rewards, auction ends, cleanups): [River](https://riverqueue.com),
  in the same database. `make compose` starts River UI on port 8080.
- Market live updates go through an in-process event bus, so the bot runs as one replica.

## Changing the schema

1. Change the structs in [internal/models/models.go](internal/models/models.go).
2. Run `make db-migrate name=<what_changed>`. ant compares the models with
   `internal/models/migrations/schema.snapshot.json` and writes the difference as a new SQL file.
3. Review the file and commit it with the updated snapshot.

For a migration written by hand (data changes), run `go run ./cmd/migrate diff --empty <name>`
and start the file with `-- +goose Up`, which goose needs.
`go test ./internal/models` fails when a model changed with no migration. With
`TEST_DATABASE_URL` set to a throwaway database, it also applies the migrations and
checks that the result matches the models.

# Contributors

Please feel free to contribute to this project. Make sure to open a Pull Request against the main branch. We welcome improvements, feature suggestions, and bug reports. For major changes, please discuss them first in an issue or in discussions before making a PR.

# License

This project is licensed under the BSD 3-Clause License - see the LICENSE.md file for details.

# Contact

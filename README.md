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
- `ghcr.io/yyewolf/rwbyadv3-migrations:<version>`: Atlas with the SQL migrations
- `oci://ghcr.io/yyewolf/charts/rwbyadv3:<version>`: the Helm chart in [charts/rwbyadv3](charts/rwbyadv3)

Deployment is pull-based: Flux in the infra repo tracks the chart with a semver range,
`>=0.0.0-0` (release candidates included) for beta and `>=0.0.0` (stable only) for prod.
The chart runs the database migrations as a pre-install/pre-upgrade Job.

# Contributors

Please feel free to contribute to this project. Make sure to open a Pull Request against the main branch. We welcome improvements, feature suggestions, and bug reports. For major changes, please discuss them first in an issue or in discussions before making a PR.

# License

This project is licensed under the BSD 3-Clause License - see the LICENSE.md file for details.

# Contact

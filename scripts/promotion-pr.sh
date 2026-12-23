#!/usr/bin/env bash
# Renders the promotion PR body for promotion-pr.yaml, from the current
# checkout (main).
#
#   promotion-pr.sh <out-dir>
#
# Writes `version` (the stable version the merge cuts and promotes) and
# `body.md` into <out-dir>. Exits 3 when there is no PR to hold: nothing
# since the last release, or main already carries the cut for this version
# and is waiting on the Promote workflow.
set -euo pipefail

out="$1"
mkdir -p "$out"

if ! rc="$(bash scripts/version.sh next-rc 2> /dev/null)"; then
  echo "nothing to release since the last stable tag" >&2
  exit 3
fi
version="${rc%-rc.*}"

# The same marker the Promote workflow reads.
marker="$(grep -m1 '^// release:' www/src/lib/content/changelog.generated.ts || true)"
stamped="$(sed -n 's#^// release: \([0-9.]*\) [0-9-]*$#\1#p' <<<"$marker")"
if [[ "$stamped" == "$version" ]]; then
  echo "main already carries the $version cut: Promote takes it from here" >&2
  exit 3
fi

last="$(bash scripts/version.sh last-stable)"
range="HEAD"
git rev-parse -q --verify "refs/tags/$last" > /dev/null && range="$last..HEAD"

notes="$(python3 tools/changelog.py notes "$version" 2> /dev/null | tail -n +2 || true)"
commits="$(git log --no-merges --format='- %s' "$range")"
count="$(wc -l <<<"$commits")"
# The first release after a long break carries hundreds of commits: list the
# newest and leave the rest to the compare view.
limit=60
if (( count > limit )); then
  more="- … and $((count - limit)) older"
  [[ -n "${GITHUB_REPOSITORY:-}" ]] &&
    more+=", see [the compare view](https://github.com/$GITHUB_REPOSITORY/compare/$last...main)"
  commits="$(head -n "$limit" <<<"$commits")"$'\n'"$more"
fi

{
  echo "Merging this PR cuts **$version**: its commit stamps the release in the"
  echo "changelog. Once Release has published the rc of the merged commit, the"
  echo "Promote workflow ships that rc to prod, behind the prod environment"
  echo "approval. Squash, rebase or merge commit all work."
  echo
  echo "### Player notes"
  echo
  if [[ -n "$notes" ]]; then
    echo "$notes"
  else
    echo "None: no commit since $last carries a \`player:\` line."
  fi
  echo
  echo "### Commits since $last ($count)"
  echo
  echo "$commits"
  echo
  echo "<sub>Rebuilt by the Promotion PR workflow on every push to main: commits pushed to this branch and edits to this body are overwritten.</sub>"
} > "$out/body.md"

echo "$version" > "$out/version"

#!/usr/bin/env bash
# Renders the promotion PR (main -> release) for the Promotion PR workflow.
#
#   promotion-pr.sh <base> <head> <out-dir>
#
# Writes into <out-dir>: `version` (the stable version the merge promotes),
# `ready` (true once the cut on <head> stamps that version, which is what the
# Promote workflow requires) and `body.md`. Exits 3 when <head> has nothing
# that <base> lacks, so there is no PR to hold.
set -euo pipefail

base="$1"
head="$2"
out="$3"
root="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$out"

if [[ "$(git rev-list --count "$base..$head")" == 0 ]]; then
  echo "$head has nothing $base lacks" >&2
  exit 3
fi

# version.sh and changelog.py read HEAD; run them on a detached worktree of
# <head> so the caller's checkout does not matter.
tree="$(mktemp -d)"
trap 'git worktree remove --force "$tree" > /dev/null 2>&1 || true' EXIT
git worktree add --detach --quiet "$tree" "$head"

rc="$(cd "$tree" && bash scripts/version.sh next-rc)"
version="${rc%-rc.*}"

# Same marker and rule as promote.yaml: only a stamped cut may be promoted.
marker="$(grep -m1 '^// release:' "$tree/www/src/lib/content/changelog.generated.ts" || true)"
stamped="$(sed -n 's#^// release: \([0-9.]*\) [0-9-]*$#\1#p' <<<"$marker")"
ready=false
[[ "$stamped" == "$version" ]] && ready=true

notes="$(cd "$tree" && python3 tools/changelog.py notes "$version" 2> /dev/null | tail -n +2 || true)"
commits="$(git log --no-merges --format='- %s' "$base..$head")"
count="$(wc -l <<<"$commits")"
# A PR body holds 65536 characters; keep the commit list well below it.
if (( ${#commits} > 50000 )); then
  commits="$(head -c 50000 <<<"$commits" | sed '$d')"$'\n'"- … and more, see the compare view"
fi

{
  echo "Merging this PR promotes the latest rc of **$version** to prod."
  echo
  if [[ "$ready" == true ]]; then
    echo "> [!NOTE]"
    echo "> The cut stamps $version in the changelog: ready to promote. Merge with a **merge commit**, not squash, so main stays an ancestor of release."
  else
    echo "> [!IMPORTANT]"
    echo "> Not cut yet, so this PR stays a draft and the Promote workflow would refuse the merge. To cut, on main:"
    echo ">"
    echo "> \`\`\`sh"
    echo "> python3 tools/changelog.py www --release $version"
    echo "> \`\`\`"
    echo ">"
    echo "> Land that commit on main; this PR then turns ready on its own."
  fi
  echo
  echo "### Player notes"
  echo
  if [[ -n "$notes" ]]; then
    echo "$notes"
  else
    echo "None: no commit since the last release carries a \`player:\` line."
  fi
  echo
  echo "### Commits ($count)"
  echo
  echo "$commits"
  echo
  echo "<sub>Kept up to date by the Promotion PR workflow on every push to main; edits to this body are overwritten.</sub>"
} > "$out/body.md"

echo "$version" > "$out/version"
echo "$ready" > "$out/ready"

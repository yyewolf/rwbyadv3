#!/usr/bin/env bash
# Computes release versions from git tags and conventional commits.
#
#   version.sh next-rc     next release candidate for HEAD, e.g. 1.2.0-rc.3
#   version.sh latest-rc   highest existing release candidate tag
#   version.sh last-stable highest existing stable tag (0.0.0 if none)
#
# Tags have no "v" prefix (1.2.0, 1.2.0-rc.1), to match the existing history.
# The bump is derived from the commits since the last stable tag:
#   "type!:" or "BREAKING CHANGE" -> major, "feat" -> minor, anything else -> patch.
set -euo pipefail

stable_re='^[0-9]+\.[0-9]+\.[0-9]+$'
rc_re='^[0-9]+\.[0-9]+\.[0-9]+-rc\.[0-9]+$'

last_stable() {
  git tag --list | grep -E "$stable_re" | sort -V | tail -n1 || true
}

latest_rc() {
  git tag --list | grep -E "$rc_re" | sort -V | tail -n1 || true
}

next_rc() {
  local base last range log major minor patch n
  last="$(last_stable)"
  if [[ -n "$last" ]]; then
    range="$last..HEAD"
  else
    last="0.0.0"
    range="HEAD"
  fi

  log="$(git log --format='%s%n%b' "$range")"
  if [[ -z "$log" ]]; then
    echo "no commits since $last, nothing to release" >&2
    exit 1
  fi

  IFS=. read -r major minor patch <<<"$last"
  if grep -qE '^[a-z]+(\([^)]*\))?!:|^BREAKING[ -]CHANGE:' <<<"$log"; then
    base="$((major + 1)).0.0"
  elif grep -qE '^feat(\([^)]*\))?:' <<<"$log"; then
    base="$major.$((minor + 1)).0"
  else
    base="$major.$minor.$((patch + 1))"
  fi

  n="$(git tag --list "$base-rc.*" | grep -E "$rc_re" | sed -E 's/.*-rc\.//' | sort -n | tail -n1 || true)"
  echo "$base-rc.$(( ${n:-0} + 1 ))"
}

case "${1:-}" in
  next-rc) next_rc ;;
  latest-rc) latest_rc ;;
  last-stable) last="$(last_stable)"; echo "${last:-0.0.0}" ;;
  *) echo "usage: $0 {next-rc|latest-rc|last-stable}" >&2; exit 2 ;;
esac

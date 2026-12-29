#!/usr/bin/env python3
"""Player-facing release notes, from the `player:` commit line.

The release process itself does not change: open a PR, merge (the rc build
ships to preprod), promote to prod by merging the promotion PR into main
(promotion-pr.yaml runs the cut below for it). This tool only renders the
notes that flow carries:

  python3 tools/changelog.py www [--release X.Y.Z]
      Regenerate CHANGELOG.md (git-cliff) and the website changelog data
      (www/src/lib/content/changelog.generated.ts). --release stamps the
      pending section with that version and today's date: run it for the
      cut commit that goes in right before promoting the release.

  python3 tools/changelog.py notes [VERSION] [--release X.Y.Z] [--all]
      Print Discord-ready patch notes: the given release, or the newest
      one that has notes (--all prints every release). --release stamps
      the pending section first, so the printed header matches the cut.

Commit convention, on top of the conventional commits the repo already uses:
every commit players will notice carries a `player:` line written in player
terms, in the PR body (the template has a section for it). The squash merge
carries the body into the commit message; the line is read anywhere in the
message, because GitHub surrounds it with checklist and co-author
paragraphs, which is not a git trailer block. A long note may wrap: it runs
until a blank line, the next `player:` line, a markdown list, heading or
quote, or a trailer such as Co-authored-by.

    feat(dungeons): themed scenery and torches in the rooms
    player: dungeons look alive now, with torches and props

Everything without a player line stays out of the player notes: internal
work is for CHANGELOG.md (git-cliff), not for players.
"""

import argparse
import datetime
import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
STABLE_RE = re.compile(r'^\d+\.\d+\.\d+$')
PLAYER_RE = re.compile(r'^[ \t]*player:[ \t]*(.*?)[ \t]*$', re.IGNORECASE)
# Lines that end a wrapped note: markdown structure (heading, list item,
# quote, fence) or a git trailer such as Co-authored-by.
NOTE_END_RE = re.compile(r'^[ \t]*(#|[-*+>] |\d+[.)] |```|[A-Za-z][\w-]*-by:)')
# The type of a conventional commit title: feat(forge)!: ... -> feat.
TYPE_RE = re.compile(r'^([a-z]+)(?:\([^)]*\))?!?:')
PR_REF_RE = re.compile(r'\s*\(#\d+\)$')
# The template ships an unedited "player: ..." example; never render it.
PLACEHOLDER_NOTES = {'', '...', '…'}


def run(cmd: list[str], cwd: Path, stdin: str | None = None) -> str:
    try:
        r = subprocess.run(
            cmd, cwd=cwd, input=stdin, capture_output=True, text=True, encoding='utf-8', check=True
        )
    except FileNotFoundError:
        sys.exit(f'changelog: {cmd[0]} not found on PATH')
    except subprocess.CalledProcessError as e:
        detail = (e.stderr or e.stdout or '').strip()
        sys.exit(f'changelog: {cmd[0]} failed\n{detail}')
    return r.stdout


def git(repo: Path, *args: str) -> str:
    return run(['git', *args], repo)


def tag_date(repo: Path, tag: str) -> str:
    # The tag's own creation date. The promote workflow's tags are
    # lightweight, so this is the rc commit's date — the same day as the
    # cut, in practice.
    return git(
        repo, 'for-each-ref', '--format=%(creatordate:format:%Y-%m-%d)', f'refs/tags/{tag}'
    ).strip()


def stable_tags(repo: Path) -> list[str]:
    tags = [t for t in git(repo, 'tag', '--list').splitlines() if STABLE_RE.match(t)]
    return sorted(tags, key=lambda t: tuple(int(p) for p in t.split('.')))


def player_notes(message: str) -> list[str]:
    # A note is a paragraph: people wrap long lines in PR bodies, so the
    # lines after `player:` belong to it until a blank line, the next
    # `player:` line, or a line that starts something else.
    raw: list[list[str]] = []
    current: list[str] | None = None
    for line in message.splitlines():
        m = PLAYER_RE.match(line)
        if m:
            current = [m.group(1)]
            raw.append(current)
        elif current is not None and line.strip() and not NOTE_END_RE.match(line):
            current.append(line.strip())
        else:
            current = None
    notes: list[str] = []
    for parts in raw:
        note = PR_REF_RE.sub('', ' '.join(p for p in parts if p).strip())
        if note.lower() in PLACEHOLDER_NOTES or note in notes:
            continue
        notes.append(note)
    return notes


def sentence_case(note: str) -> str:
    """Start a note with a capital: commit habits write them lowercase, but
    the changelog page and Discord read them as sentences. A note that
    opens with a command (/begin) or a symbol is left alone."""
    if note[:1].islower():
        return note[0].upper() + note[1:]
    return note


def collect(repo: Path, start: str | None, end: str) -> list[str]:
    return [note for _, note in collect_typed(repo, start, end)]


def collect_typed(repo: Path, start: str | None, end: str) -> list[tuple[str, str]]:
    """The player notes of a range, oldest first, each with the conventional
    type of its commit ('feat', 'fix', ...; '' when the title has none)."""
    rng = end if start is None else f'{start}..{end}'
    raw = git(repo, 'log', '--format=%x1f%B%x1e', rng)
    notes: list[tuple[str, str]] = []
    seen: set[str] = set()
    for record in reversed(raw.split('\x1e')):  # oldest first
        message = record.strip().lstrip('\x1f')
        if not message:
            continue
        title = TYPE_RE.match(message)
        for note in map(sentence_case, player_notes(message)):
            if note not in seen:
                seen.add(note)
                notes.append((title.group(1) if title else '', note))
    return notes


def next_stable(repo: Path) -> str | None:
    # version.sh is bash; run it as such so the release notes do not depend
    # on what /bin/sh points at. The only expected failure is an empty range.
    r = subprocess.run(
        ['bash', str(ROOT / 'scripts' / 'version.sh'), 'next-rc'],
        cwd=repo,
        capture_output=True,
        text=True,
        encoding='utf-8',
    )
    if r.returncode == 0:
        return r.stdout.strip().split('-rc.', 1)[0]
    if 'nothing to release' in r.stderr:
        return None
    sys.exit(f'changelog: version.sh failed\n{(r.stderr or "").strip()}')


def releases(repo: Path) -> list[dict]:
    tags = stable_tags(repo)
    out = []
    for i, tag in enumerate(tags):
        start = tags[i - 1] if i > 0 else None
        out.append({'version': tag, 'date': tag_date(repo, tag), 'notes': collect(repo, start, tag)})
    version = next_stable(repo)
    if version:
        out.append(
            {
                'version': version,
                'date': None,
                'notes': collect(repo, tags[-1] if tags else None, 'HEAD'),
            }
        )
    return out


def stamp_pending(rels: list[dict], version: str) -> list[dict]:
    """Label the pending section as the release being promoted."""
    pending = rels[-1] if rels and rels[-1]['date'] is None else None
    if pending:
        pending['version'] = version
        pending['date'] = datetime.date.today().isoformat()
    return rels


def write_www(repo: Path, rels: list[dict]) -> Path:
    entries = []
    for rel in rels:
        if not rel['notes']:
            continue  # a release without player notes is not worth a section
        notes = ', '.join(json.dumps(n) for n in rel['notes'])
        date = json.dumps(rel['date']) if rel['date'] else 'null'
        entries.append(
            f"\t{{ version: {json.dumps(rel['version'])}, date: {date}, notes: [{notes}] }}"
        )
    body = ',\n'.join(entries)
    # A marker the Promote workflow reads instead of parsing the entries
    # (prettier wraps long entries, so the TS itself is not greppable).
    newest = rels[-1] if rels else None
    if newest and newest['date']:
        marker = f"// release: {newest['version']} {newest['date']}"
    else:
        marker = '// release: none'
    content = f"""// Generated by tools/changelog.py from the `player:` commit lines.
// Rerun `python3 tools/changelog.py www [--release X.Y.Z]` when cutting a release. Do not edit by hand.
// The marker below describes the newest section: stamped once the release is cut.
{marker}

export interface Release {{
\tversion: string;
\t/** Release date (YYYY-MM-DD), null while unreleased. */
\tdate: string | null;
\tnotes: string[];
}}

export const RELEASES: Release[] = [
{body}
];
"""
    path = repo / 'www' / 'src' / 'lib' / 'content' / 'changelog.generated.ts'
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding='utf-8')
    # Prettier is the formatting authority: hand the file over so regens stay
    # byte-stable against `prettier --check`.
    run(['npx', 'prettier', '--write', str(path)], repo)
    return path


def write_dev_changelog(repo: Path, tag: str | None) -> None:
    args = ['npx', 'git-cliff', '-o', 'CHANGELOG.md']
    if tag:
        # The promote workflow creates the tag later; --tag renders the
        # pending section under its final version and date already.
        args += ['--tag', tag]
    run(args, repo)


ZWSP = '​'


def discord_safe(note: str) -> str:
    """Keep a paste into Discord from pinging or reformatting."""
    note = note.replace('@', '@' + ZWSP)
    if note.startswith(('#', '>', '*', '`')):
        note = '\\' + note
    return note


def print_notes(rels: list[dict], version: str | None, all_releases: bool) -> None:
    if all_releases:
        shown = rels
    elif version:
        shown = [r for r in rels if r['version'] == version]
        if not shown:
            sys.exit(f'changelog: no release {version}')
    else:
        shown = [r for r in reversed(rels) if r['notes']][:1]
    printed = False
    for rel in shown:
        if not rel['notes']:
            continue
        suffix = f" ({rel['date']})" if rel['date'] else ' (unreleased)'
        if printed:
            print()
        print(f"**{rel['version']}{suffix}**")
        for note in rel['notes']:
            print(f'- {discord_safe(note)}')
        printed = True
    if not printed:
        print('no player notes yet: player-visible commits need a `player:` line', file=sys.stderr)
        sys.exit(1)


def main() -> None:
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    parser.add_argument('--repo', type=Path, default=ROOT, help='repository to read (default: this one)')
    parser.add_argument('command', choices=['www', 'notes'])
    parser.add_argument(
        '--release', metavar='X.Y.Z', help='www: stamp the pending section as this release'
    )
    parser.add_argument('version', nargs='?', help='notes: a specific release to print')
    parser.add_argument('--all', action='store_true', help='notes: every release')
    args = parser.parse_args()

    repo: Path = args.repo.resolve()
    if args.release and not STABLE_RE.match(args.release):
        sys.exit(f'changelog: --release expects X.Y.Z, got {args.release!r}')
    if args.command == 'www' and (args.version or args.all):
        sys.exit("changelog: the version argument and --all belong to 'notes'")
    if args.release:
        if args.release in git(repo, 'tag', '--list', args.release).split():
            sys.exit(f'changelog: tag {args.release} already exists')
        computed = next_stable(repo)
        if computed is None:
            sys.exit('changelog: --release needs a pending section: there is nothing to release')
        if computed != args.release:
            sys.exit(
                f'changelog: --release {args.release} but scripts/version.sh computes {computed}:'
                ' the stamp must match the version the rc tags carry'
            )
    rels = releases(repo)
    if args.release:
        rels = stamp_pending(rels, args.release)
    if args.command == 'www':
        write_dev_changelog(repo, args.release)
        path = write_www(repo, rels)
        total = sum(len(r['notes']) for r in rels)
        print(f'CHANGELOG.md and {path.relative_to(repo)} written ({total} player notes)')
    else:
        print_notes(rels, args.version, args.all)


if __name__ == '__main__':
    main()

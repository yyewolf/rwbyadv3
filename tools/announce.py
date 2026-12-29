#!/usr/bin/env python3
"""Post a release's player notes to the Discord changelog channel.

  python3 tools/announce.py VERSION [--dry-run]

A stable version (1.2.0) posts every note since the previous stable. A
release candidate (1.2.0-rc.3) posts only what is new since the tag before
it, so preprod testers never read the same note twice. A release without
player notes posts nothing. Notes from `fix` commits go under Fixes, all
others under New.

Reads DISCORD_TOKEN and CHANGELOG_CHANNEL_ID, both kept in the GitHub
environment of the release (beta, prod). --dry-run needs neither.
"""

import argparse
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from changelog import ROOT, STABLE_RE, collect_typed, discord_safe, git, stable_tags  # noqa: E402

API = 'https://discord.com/api/v10'
RC_RE = re.compile(r'^\d+\.\d+\.\d+-rc\.\d+$')
CHANGELOG_URL = 'https://rwbyadventures.com/changelog/'
MESSAGE_LIMIT = 2000
SUPPRESS_EMBEDS = 1 << 2
ATTEMPTS = 5


def previous_tag(repo: Path, version: str) -> str | None:
    """The tag whose notes readers of this version have already seen."""
    if STABLE_RE.match(version):
        tags = stable_tags(repo)
        i = tags.index(version)
        return tags[i - 1] if i > 0 else None
    # The nearest release under the rc, stable or not. Walking the history
    # also covers commits whose own Release run was cancelled by a newer push.
    return git(repo, 'describe', '--tags', '--abbrev=0', '--match', '[0-9]*', f'{version}^').strip()


def render(version: str, notes: list[tuple[str, str]]) -> list[str]:
    """The messages to send, each within Discord's length limit."""
    sections = [
        ('New', [note for kind, note in notes if kind != 'fix']),
        ('Fixes', [note for kind, note in notes if kind == 'fix']),
    ]
    # A heading travels with the line after it, so a split never strands it at
    # the end of a message.
    blocks: list[str] = []
    heading = f'## RWBY Adventures {version}\n'
    for title, section in sections:
        if section:
            heading += f'### {title}\n'
        for note in section:
            blocks.append(heading + f'- {discord_safe(note)}')
            heading = ''
    if STABLE_RE.match(version):
        blocks.append(f'-# Every release: {CHANGELOG_URL}')
    messages: list[str] = []
    for block in blocks:
        if len(block) > MESSAGE_LIMIT:
            block = block[: MESSAGE_LIMIT - 1] + '…'
        if messages and len(messages[-1]) + 1 + len(block) <= MESSAGE_LIMIT:
            messages[-1] += '\n' + block
        else:
            messages.append(block)
    return messages


def send(token: str, channel: str, content: str) -> str:
    """Post one message and return its id."""
    body = json.dumps(
        {'content': content, 'flags': SUPPRESS_EMBEDS, 'allowed_mentions': {'parse': []}}
    ).encode()
    for attempt in range(1, ATTEMPTS + 1):
        request = urllib.request.Request(
            f'{API}/channels/{channel}/messages',
            data=body,
            headers={
                'Authorization': f'Bot {token}',
                'Content-Type': 'application/json',
                # Discord refuses urllib's default user agent.
                'User-Agent': 'DiscordBot (https://rwbyadventures.com, 1.0)',
            },
        )
        try:
            with urllib.request.urlopen(request, timeout=30) as response:
                return json.load(response)['id']
        except urllib.error.HTTPError as e:
            # Only a rate limit is retried: it guarantees nothing was posted,
            # where a server error may hide a message that went through.
            if e.code != 429 or attempt == ATTEMPTS:
                sys.exit(f'announce: Discord answered {e.code}: {e.read().decode(errors="replace")}')
            time.sleep(float(e.headers.get('Retry-After') or attempt))
    raise AssertionError('unreachable')


def main() -> None:
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    parser.add_argument('version', help='release tag to announce')
    parser.add_argument('--dry-run', action='store_true', help='print the messages, send nothing')
    args = parser.parse_args()

    if not (STABLE_RE.match(args.version) or RC_RE.match(args.version)):
        sys.exit(f'announce: {args.version!r} is not a release tag')
    if not git(ROOT, 'tag', '--list', args.version).strip():
        sys.exit(f'announce: no tag {args.version}')

    notes = collect_typed(ROOT, previous_tag(ROOT, args.version), args.version)
    if not notes:
        print(f'{args.version} has no player notes: nothing to announce')
        return
    messages = render(args.version, notes)
    if args.dry_run:
        print('\n---\n'.join(messages))
        return

    token = os.environ.get('DISCORD_TOKEN', '')
    channel = os.environ.get('CHANGELOG_CHANNEL_ID', '')
    if not token or not channel:
        sys.exit('announce: DISCORD_TOKEN and CHANGELOG_CHANNEL_ID must be set')
    for message in messages:
        print(f'posted message {send(token, channel, message)}')


if __name__ == '__main__':
    main()

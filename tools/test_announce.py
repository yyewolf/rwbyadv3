"""Tests for the Discord release post: python3 -m unittest tools/test_announce.py"""

import io
import json
import subprocess
import sys
import tempfile
import unittest
import urllib.error
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import announce  # noqa: E402
from changelog import collect_typed  # noqa: E402


class Render(unittest.TestCase):
    def test_stable_separates_fixes_and_links_the_changelog(self):
        notes = [('fix', 'No more crash'), ('feat', 'Faster pulls'), ('perf', 'Quicker pages')]
        self.assertEqual(announce.render('1.2.0', notes), [
            '## RWBY Adventures 1.2.0\n'
            '### New\n- Faster pulls\n- Quicker pages\n'
            '### Fixes\n- No more crash\n'
            '-# Every release: https://rwbyadventures.com/changelog/'
        ])

    def test_rc_has_no_link_and_no_empty_section(self):
        self.assertEqual(announce.render('1.2.0-rc.1', [('fix', 'No more crash')]),
                         ['## RWBY Adventures 1.2.0-rc.1\n### Fixes\n- No more crash'])

    def test_long_releases_split_between_notes(self):
        # Every split point: a heading must never end a message.
        for size in range(250, 350):
            notes = [('feat' if i < 15 else 'fix', f'{i} ' + 'x' * size) for i in range(30)]
            messages = announce.render('1.2.0', notes)
            self.assertGreater(len(messages), 1)
            for message in messages:
                self.assertLessEqual(len(message), announce.MESSAGE_LIMIT)
                self.assertFalse(message.split('\n')[-1].startswith('#'))
            lines = [x for x in '\n'.join(messages).split('\n') if x.startswith('- ')]
            self.assertEqual(lines, [f'- {n}' for _, n in notes])

    def test_oversized_note_is_cut(self):
        messages = announce.render('1.2.0', [('feat', 'x' * 5000)])
        self.assertTrue(all(len(m) <= announce.MESSAGE_LIMIT for m in messages))


class Ranges(unittest.TestCase):
    def test_rc_posts_only_what_is_new_and_stable_posts_all(self):
        with tempfile.TemporaryDirectory() as tmp:
            repo = Path(tmp)

            def git(*args):
                subprocess.run(['git', '-c', 'user.name=t', '-c', 'user.email=t@t',
                                '-c', 'commit.gpgsign=false', '-c', 'tag.gpgsign=false', *args],
                               cwd=repo, check=True, capture_output=True)

            def commit(message, *tags):
                git('commit', '--allow-empty', '-m', message)
                for tag in tags:
                    git('tag', tag)

            git('init')
            commit('feat: a\n\nplayer: first', '1.0.0-rc.1', '1.0.0')
            commit('fix(forge)!: b\n\nplayer: second', '1.1.0-rc.1')
            commit('feat: untagged\n\nplayer: third')
            commit('feat: c\n\nplayer: fourth', '1.1.0-rc.2')
            commit('chore(release): cut 1.1.0', '1.1.0-rc.3', '1.1.0')

            def notes(version):
                return collect_typed(repo, announce.previous_tag(repo, version), version)

            self.assertEqual(notes('1.1.0-rc.1'), [('fix', 'Second')])
            self.assertEqual(notes('1.1.0-rc.2'), [('feat', 'Third'), ('feat', 'Fourth')])
            self.assertEqual(notes('1.1.0-rc.3'), [])
            self.assertEqual(notes('1.1.0'),
                             [('fix', 'Second'), ('feat', 'Third'), ('feat', 'Fourth')])


class Send(unittest.TestCase):
    def error(self, code, headers=None):
        return urllib.error.HTTPError('u', code, 'm', headers or {}, io.BytesIO(b'{}'))

    def test_retries_a_rate_limit_and_pings_no_one(self):
        ok = io.BytesIO(b'{"id": "42"}')
        with mock.patch.object(announce.urllib.request, 'urlopen',
                               side_effect=[self.error(429, {'Retry-After': '0.5'}), ok]) as call, \
                mock.patch.object(announce.time, 'sleep') as sleep:
            self.assertEqual(announce.send('t', '1', 'hi'), '42')
        sleep.assert_called_once_with(0.5)
        self.assertEqual(json.loads(call.call_args.args[0].data)['allowed_mentions'], {'parse': []})

    def test_other_errors_fail_at_once(self):
        with mock.patch.object(announce.urllib.request, 'urlopen',
                               side_effect=self.error(403)) as call:
            with self.assertRaises(SystemExit):
                announce.send('t', '1', 'hi')
        self.assertEqual(call.call_count, 1)


if __name__ == '__main__':
    unittest.main()

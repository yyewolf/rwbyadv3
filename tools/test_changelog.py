"""Tests for the player note parser: python3 -m unittest tools/test_changelog.py"""

import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from changelog import player_notes, sentence_case  # noqa: E402


class PlayerNotes(unittest.TestCase):
    def test_one_line(self):
        self.assertEqual(player_notes('feat: x\n\nplayer: the site has a changelog page now\n'),
                         ['the site has a changelog page now'])

    def test_wrapped_notes_join_until_the_next_note(self):
        # The #150 body: two notes, each wrapped over several lines.
        body = (
            '### Player notes\n\n'
            'player: Opening the game before /begin now shows a welcome screen that\n'
            'starts your account and opens your first box, or skips straight to Home.\n'
            'player: /begin is one short message with an Open your box button, and\n'
            "new players get a getting started list on the game's Home that Hide\n"
            'removes on every device.\n\n'
            '### Testing\n'
        )
        self.assertEqual(player_notes(body), [
            'Opening the game before /begin now shows a welcome screen that starts your'
            ' account and opens your first box, or skips straight to Home.',
            '/begin is one short message with an Open your box button, and new players get'
            " a getting started list on the game's Home that Hide removes on every device.",
        ])

    def test_indented_wrap(self):
        self.assertEqual(player_notes('    player: dungeons look alive now,\n    with torches\n'),
                         ['dungeons look alive now, with torches'])

    def test_stops_at_structure_and_trailers(self):
        body = (
            'player: a note\n'
            '- [x] checklist item\n'
            'player: another note\n'
            'Co-authored-by: someone <a@b.c>\n'
            'player: third\n'
            '### Testing\n'
        )
        self.assertEqual(player_notes(body), ['a note', 'another note', 'third'])

    def test_placeholder_pr_ref_and_duplicates(self):
        body = 'player: ...\n\nplayer: faster pulls (#12)\n\nplayer: faster pulls\n'
        self.assertEqual(player_notes(body), ['faster pulls'])

    def test_prose_mention_is_not_a_note(self):
        self.assertEqual(player_notes('lines ride a `player:` commit trailer\n'), [])


class SentenceCase(unittest.TestCase):
    def test_capitalizes_a_lowercase_start(self):
        self.assertEqual(sentence_case('the site has a changelog page now'),
                         'The site has a changelog page now')

    def test_leaves_commands_and_capitals(self):
        for note in ('/begin is one short message', 'Opening the game', ''):
            self.assertEqual(sentence_case(note), note)


if __name__ == '__main__':
    unittest.main()

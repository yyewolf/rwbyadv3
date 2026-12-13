#!/usr/bin/env python3
"""Unit tests for the v2 -> v3 Grimm card mapping in port_grimm.py."""

import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import port_attacks as pa
import port_grimm as pg


# A copy of RWBY-Adventuresv2/grimms/Beowolf.go.
SAMPLE_GO = '''package grimms

var beowolf = GrimmStruct{
\tName:         "Beowolf",
\tRarity:       5,
\tImageAuthors: "Rooster Teeth Anim.",
\tCategory:     "Classic",
\tStats: GrimmStatsStruct{
\t\tHealth:      180,
\t\tArmor:       20,
\t\tDamage:      48,
\t\tHealing:     0,
\t\tDodgeChance: 5,
\t},
\tAttacks: []GrimmAttacksStruct{
\t\t{
\t\t\tName:       "Lunge",
\t\t\tSpeed:      26,
\t\t\tStunChance: 23,
\t\t\tDamages:    38,
\t\t\tHeal:       0,
\t\t\tEvery:      3,
\t\t\tLastUsed:   -5,
\t\t},
\t\t{
\t\t\tName:       "Claws Strike",
\t\t\tSpeed:      21,
\t\t\tStunChance: 31,
\t\t\tDamages:    25,
\t\t\tHeal:       0,
\t\t\tEvery:      2,
\t\t\tLastUsed:   -5,
\t\t},
\t\t{
\t\t\tName:       "Bite",
\t\t\tSpeed:      14,
\t\t\tStunChance: 24,
\t\t\tDamages:    40,
\t\t\tHeal:       0,
\t\t\tEvery:      3,
\t\t\tLastUsed:   -5,
\t\t},
\t\t{
\t\t\tName:       "Leap",
\t\t\tSpeed:      19,
\t\t\tStunChance: 28,
\t\t\tDamages:    45,
\t\t\tHeal:       0,
\t\t\tEvery:      4,
\t\t\tLastUsed:   -5,
\t\t},
\t},
\tSpePriority: 1,
\tSpecial: GrimmSpe{
\t\tEvery: 4,
\t\tMain: func(stats *GrimmStatsStruct, semblance *GrimmSpe) (d GrimmSpeUsed) {
\t\t\td.Damage = 53
\t\t\treturn
\t\t},
\t\tCustomData: make(map[string]interface{}),
\t\tDesc:       "Deals more damage than a normal ability.",
\t},
}
'''

# A Grimm whose every attack has Every >= 3, like Cenitaur: one attack must be
# freed so the card keeps a move with no cooldown.
GATED_GO = '''package grimms

var gated = GrimmStruct{
\tName:         "Gated",
\tRarity:       5,
\tCategory:     "Limited",
\tStats: GrimmStatsStruct{
\t\tHealth:      170,
\t\tArmor:       15,
\t\tDamage:      45,
\t\tHealing:     0,
\t\tDodgeChance: 3,
\t},
\tAttacks: []GrimmAttacksStruct{
\t\t{
\t\t\tName:       "Smash",
\t\t\tSpeed:      29,
\t\t\tStunChance: 21,
\t\t\tDamages:    39,
\t\t\tHeal:       0,
\t\t\tEvery:      3,
\t\t\tLastUsed:   -5,
\t\t},
\t\t{
\t\t\tName:       "Chant",
\t\t\tSpeed:      24,
\t\t\tStunChance: 12,
\t\t\tDamages:    34,
\t\t\tHeal:       0,
\t\t\tEvery:      3,
\t\t\tLastUsed:   -5,
\t\t},
\t\t{
\t\t\tName:       "Intimidate",
\t\t\tSpeed:      14,
\t\t\tStunChance: 31,
\t\t\tDamages:    37,
\t\t\tHeal:       0,
\t\t\tEvery:      3,
\t\t\tLastUsed:   -5,
\t\t},
\t\t{
\t\t\tName:       "Rupture",
\t\t\tSpeed:      17,
\t\t\tStunChance: 23,
\t\t\tDamages:    36,
\t\t\tHeal:       0,
\t\t\tEvery:      3,
\t\t\tLastUsed:   -5,
\t\t},
\t},
\tSpePriority: 6,
\tSpecial: GrimmSpe{
\t\tEvery: 5,
\t\tMain: func(stats *GrimmStatsStruct, semblance *GrimmSpe) (d GrimmSpeUsed) {
\t\t\td.Damage = semblance.CustomData["taken"].(int)
\t\t\tsemblance.CustomData["taken"] = 0
\t\t\treturn
\t\t},
\t\tCustomData: make(map[string]interface{}),
\t\tDesc:       "Deals the damage you've received.",
\t},
}
'''


def write_repo(tmpdir):
    grimms = Path(tmpdir) / "grimms"
    grimms.mkdir()
    (grimms / "Beowolf.go").write_text(SAMPLE_GO)
    (grimms / "Loader.go").write_text("package grimms\n")
    (grimms / "Spe.go").write_text("package grimms\n")
    return grimms


class TestParseV2Grimm(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        write_repo(cls.tmp.name)
        cls.grimms = pg.parse_v2_repo(Path(cls.tmp.name))
        cls.grimm = cls.grimms["Beowolf"]

    @classmethod
    def tearDownClass(cls):
        cls.tmp.cleanup()

    def test_repo_skips_loader_and_spe(self):
        self.assertEqual(list(self.grimms), ["Beowolf"])

    def test_identity_and_stats(self):
        self.assertEqual(self.grimm["name"], "Beowolf")
        self.assertEqual(self.grimm["category"], "Classic")
        self.assertEqual(self.grimm["priority"], 1)
        self.assertEqual(self.grimm["stats"], {"Health": 180, "Armor": 20, "Damage": 48,
                                               "Healing": 0, "DodgeChance": 5})

    def test_attacks(self):
        self.assertEqual(len(self.grimm["attacks"]), 4)
        self.assertEqual(self.grimm["attacks"][0],
                         {"name": "Lunge", "speed": 26, "stun": 23,
                          "damages": 38, "heal": 0, "every": 3})

    def test_special(self):
        semb = self.grimm["semblance"]
        self.assertEqual(semb["every"], 4)
        self.assertEqual(semb["desc"], "Deals more damage than a normal ability.")
        constants, other = pa.semblance_parts(semb["body"])
        self.assertEqual(constants, {"Damage": 53})
        self.assertEqual(other, [])


class TestGrimmCard(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        write_repo(cls.tmp.name)
        cls.grimms = pg.parse_v2_repo(Path(cls.tmp.name))
        cls.card = pg.grimm_card("Beowolf", cls.grimms["Beowolf"])
        cls.gated = pg.grimm_card("Gated", pg.parse_v2_grimm(
            _write_one(cls.tmp.name, "Gated.go", GATED_GO)))

    @classmethod
    def tearDownClass(cls):
        cls.tmp.cleanup()

    def test_identity(self):
        self.assertEqual(self.card["id"], "beowolf")
        self.assertEqual(self.card["name"], "Beowolf")
        self.assertEqual(self.card["type"], "grimm")
        self.assertEqual(self.card["team"], "Grimm")
        self.assertEqual(self.card["categories"], ["Grimm", "Classic"])

    def test_base_stats(self):
        # speed is the v2 DodgeChance, like the character importer; aura is
        # half of health
        self.assertEqual(self.card["base_stats"],
                         {"health": 180, "aura": 90, "armor": 20,
                          "damage": 48, "healing": 0, "speed": 5})

    def test_attack_lunge(self):
        lunge = self.card["attacks"][0]
        self.assertEqual(lunge["id"], "lunge")
        self.assertEqual(lunge["name"], "Lunge")
        self.assertEqual(lunge["power"], 61)  # round(1.6 * 38)
        self.assertEqual(lunge["speed"], 26)
        self.assertEqual(lunge["stun"], 23)
        self.assertEqual(lunge["cooldown"], 2)  # Every 3 -> 3 - 1

    def test_attack_cooldowns(self):
        by_id = {a["id"]: a for a in self.card["attacks"]}
        # Claws Strike has Every 2, below the cooldown threshold
        self.assertEqual(by_id["claws_strike"]["cooldown"], 0)
        self.assertEqual(by_id["bite"]["cooldown"], 2)
        self.assertEqual(by_id["leap"]["cooldown"], 3)

    def test_semblance_from_special(self):
        semb = self.card["semblance"]
        self.assertEqual(semb["power"], 85)  # round(1.6 * 53)
        self.assertEqual(semb["aura_cost"], 60)  # clamp(15 * 4, 20, 60)
        self.assertEqual(semb["desc"], "Deals more damage than a normal ability.")
        self.assertEqual(semb["speed"], 10)  # SpePriority 1 * 10
        self.assertEqual(semb["name"], "Beowolf's Semblance")

    def test_gated_grimm_frees_an_attack(self):
        # Every attack had Every 3: the weakest attack loses its cooldown so
        # the card keeps a free move.
        self.assertTrue(any(a["cooldown"] == 0 for a in self.gated["attacks"]))
        self.assertEqual(self.gated["id"], "gated")
        self.assertEqual(self.gated["categories"], ["Grimm", "Limited"])

    def test_gated_grimm_todo_semblance(self):
        # A Main doing more than setting constants ports like the character
        # importer: fallback power plus a TODO(script).
        self.assertTrue(self.gated["semblance"]["todo"].startswith("v2 deals the damage taken"))
        self.assertEqual(self.gated["semblance"]["power"], pa.FALLBACK_SEMBLANCE_POWER)


class TestGrimmId(unittest.TestCase):
    def test_kebab_case(self):
        cases = [
            ("Beowolf", "beowolf"),
            ("Petra_Geist", "petra-geist"),
            ("Queen_Lancer", "queen-lancer"),
            ("Regular_Deathstalker", "regular-deathstalker"),
        ]
        for stem, want in cases:
            with self.subTest(stem=stem):
                self.assertEqual(pg.grimm_id(stem), want)


class TestEmit(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        write_repo(cls.tmp.name)
        cls.grimms = pg.parse_v2_repo(Path(cls.tmp.name))
        cls.text = pg.emit_grimm_card(pg.grimm_card("Beowolf", cls.grimms["Beowolf"]))

    @classmethod
    def tearDownClass(cls):
        cls.tmp.cleanup()

    def test_key_lines(self):
        for line in ("id: beowolf", "name: Beowolf", "type: grimm", "team: Grimm",
                     "categories: [Grimm, Classic]", "  health: 180", "  aura: 90",
                     "    power: 61", "    cooldown: 2", "  aura_cost: 60",
                     "  power: 85"):
            with self.subTest(line=line):
                self.assertIn(line, self.text)

    def test_no_variants(self):
        self.assertNotIn("variants", self.text)


def _write_one(tmpdir, filename, content):
    path = Path(tmpdir) / "grimms" / filename
    path.write_text(content)
    return path


if __name__ == "__main__":
    unittest.main()

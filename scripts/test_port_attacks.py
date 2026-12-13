#!/usr/bin/env python3
"""Unit tests for the v2 -> v3 card mapping in port_attacks.py."""

import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import port_attacks as pa


def v2attack(name="Hit", damages=40, speed=10, stun=0, heal=0, every=2):
    return {"name": name, "damages": damages, "speed": speed, "stun": stun,
            "heal": heal, "every": every}


class TestPower(unittest.TestCase):
    def test_table(self):
        # (damages, damage_stat, expected)
        cases = [
            (34, 40, 85),      # An Ren's Lotus Attack
            (53, 40, 133),     # Blossom Spirit, under the clamp
            (55, 40, 138),     # above 100: strongest attacks clamp later
            (0, 40, 0),        # utility attacks keep zero power
            (200, 40, 150),    # clamped high
            (2, 40, 20),       # clamped low
            (100, 0, 150),     # zero damage stat guards against /0
            (33, 40, 83),      # 82.5 rounds half up
        ]
        for damages, stat, want in cases:
            with self.subTest(damages=damages, stat=stat):
                self.assertEqual(pa.power_of(damages, stat), want)


class TestHeal(unittest.TestCase):
    def test_table(self):
        # (heal, healing_stat, expected)
        cases = [
            (0, 10, 0),      # no heal stays 0
            (42, 20, 210),   # Jaune's Patch up
            (5, 11, 45),     # 45.45 rounds down
            (10, 0, 1000),   # healing stat 0 guards against /0
        ]
        for heal, stat, want in cases:
            with self.subTest(heal=heal, stat=stat):
                self.assertEqual(pa.heal_of(heal, stat), want)


class TestCooldown(unittest.TestCase):
    def test_table(self):
        cases = [(1, 0), (2, 0), (3, 2), (4, 3), (5, 4), (0, 0)]
        for every, want in cases:
            with self.subTest(every=every):
                self.assertEqual(pa.cooldown_of(every), want)


class TestAura(unittest.TestCase):
    def test_table(self):
        cases = [(175, 88), (150, 75), (143, 72), (1, 1)]
        for health, want in cases:
            with self.subTest(health=health):
                self.assertEqual(pa.aura_of(health), want)


class TestAuraCost(unittest.TestCase):
    def test_table(self):
        cases = [(1, 20), (2, 30), (3, 45), (4, 60), (5, 60), (0, 20)]
        for every, want in cases:
            with self.subTest(every=every):
                self.assertEqual(pa.aura_cost_of(every), want)


class TestSemblanceSpeed(unittest.TestCase):
    def test_table(self):
        cases = [(1, 10), (5, 50), (6, 60), (0, 0)]
        for priority, want in cases:
            with self.subTest(priority=priority):
                self.assertEqual(pa.semblance_speed(priority), want)


class TestAttackIds(unittest.TestCase):
    def test_snake_case(self):
        cases = [("Lotus Attack", "lotus_attack"), ("Bamboo hit", "bamboo_hit"),
                 ("Heal up!", "heal_up"), ("  ", "attack")]
        for name, want in cases:
            with self.subTest(name=name):
                self.assertEqual(pa.attack_id(name), want)

    def test_unique(self):
        self.assertEqual(
            pa.unique_attack_ids(["Slow Aim", "Hilt Slap", "Slow Aim"]),
            ["slow_aim", "hilt_slap", "slow_aim_2"])


class TestPickAttacks(unittest.TestCase):
    def test_four_or_fewer_keeps_order(self):
        attacks = [v2attack(f"A{i}", damages=i) for i in range(4)]
        kept, strikes = pa.pick_attacks(attacks)
        self.assertEqual([a["name"] for a in kept], ["A0", "A1", "A2", "A3"])
        self.assertEqual(strikes, 0)

    def test_more_than_four_keeps_highest_damage_in_order(self):
        attacks = [v2attack("Weak", 10), v2attack("Strong", 90), v2attack("Mid", 50),
                   v2attack("Low", 20), v2attack("High", 80)]
        kept, strikes = pa.pick_attacks(attacks)
        # the four highest damages are Strong/High/Mid/Low, reported in v2 order
        self.assertEqual([a["name"] for a in kept], ["Strong", "Mid", "Low", "High"])
        self.assertEqual(strikes, 0)

    def test_padding_adds_strike(self):
        kept, strikes = pa.pick_attacks([v2attack("A"), v2attack("B")])
        self.assertEqual(len(kept), 2)
        self.assertEqual(strikes, 2)


class TestEnsureFreeAttack(unittest.TestCase):
    def test_free_when_an_attack_has_every_below_three(self):
        attacks = [v2attack(every=4), v2attack(every=3), v2attack(every=2)]
        self.assertFalse(pa.ensure_free_attack(attacks))
        self.assertEqual(attacks[2]["every"], 2)

    def test_weakest_loses_cooldown_when_all_gated(self):
        attacks = [v2attack("Big", damages=90, every=3), v2attack("Small", damages=10, every=5)]
        self.assertTrue(pa.ensure_free_attack(attacks))
        self.assertEqual(attacks[1]["every"], 2)
        self.assertEqual(attacks[0]["every"], 3)


class TestSemblanceBodies(unittest.TestCase):
    def test_pure_constants(self):
        constants, other = pa.semblance_parts("d.Damage = 55\n\t\t\treturn\n\t\t")
        self.assertEqual(constants, {"Damage": 55})
        self.assertEqual(other, [])

    def test_multiple_constants(self):
        constants, other = pa.semblance_parts("d.Damage = 55\nd.StunChance = 51\nreturn")
        self.assertEqual(constants, {"Damage": 55, "StunChance": 51})
        self.assertEqual(other, [])

    def test_stats_mutation_is_extra(self):
        constants, other = pa.semblance_parts(
            'stats.DodgeChance = 72\nd.Heal = 10\nsemblance.CustomData["resetIn"] = 1\nreturn')
        self.assertEqual(constants, {"Heal": 10})
        self.assertEqual(len(other), 2)

    def test_todo_summaries(self):
        cases = [
            ('d.Damage = semblance.CustomData["taken"].(int)\n'
             'semblance.CustomData["taken"] = 0\nreturn',
             {},
             "v2 deals the damage taken since the last semblance use"),
            ('d.Damage = int(float64(semblance.CustomData["taken"].(int)) * 1.0 / 4.0)\n'
             'semblance.CustomData["taken"] = 0\nreturn',
             {},
             "v2 deals a quarter of the damage taken since the last semblance use"),
            ('semblance.CustomData["oldDamages"] = stats.Damage\n'
             'stats.Damage = int(float64(stats.Damage) * float64(1.2))\n'
             'semblance.CustomData["resetIn"] = 2\nreturn',
             {},
             "v2 multiplies the damage stat by 1.2 for 2 turn(s)"),
            ('stats.Armor += stats.Armor\n'
             'semblance.CustomData["resetIn"] = 1\nreturn',
             {},
             "v2 doubles the armor stat for 1 turn(s)"),
            ('stats.DodgeChance = 72\n'
             'semblance.CustomData["resetIn"] = 1\nreturn',
             {"Heal": 10},
             "v2 also sets the dodge chance to 72 for 1 turn(s)"),
        ]
        for body, constants, want in cases:
            with self.subTest(body=body[:40]):
                got = pa.todo_summary(constants, [l for l in body.splitlines() if l.strip() != "return"])
                self.assertEqual(got, want)


class TestSemblanceYaml(unittest.TestCase):
    def test_constant_damage_normalizes_like_attacks(self):
        fields, todo = pa.semblance_yaml({"Damage": 55}, [], 40, 10)
        self.assertEqual(fields, {"power": 138})
        self.assertIsNone(todo)

    def test_heal_and_stun(self):
        fields, todo = pa.semblance_yaml({"Heal": 10, "StunChance": 44}, [], 40, 10)
        self.assertEqual(fields, {"heal": 100, "stun": 44})
        self.assertIsNone(todo)

    def test_no_constants_falls_back(self):
        fields, todo = pa.semblance_yaml({}, ["stats.Armor += stats.Armor"], 40, 0)
        self.assertEqual(fields, {"power": pa.FALLBACK_SEMBLANCE_POWER})
        self.assertIn("armor", todo)


SAMPLE_GO = '''package chars

var sample = CharacterStruct{
\tName:         "Sample Character",
\tWeapon:       "/",
\tParent:       "Sample Character",
\tRarity:       5,
\tCategory:     "Test Team",
\tStats: CharacterStatsStruct{
\t\tHealth:      175,
\t\tArmor:       25,
\t\tDamage:      40,
\t\tHealing:     10,
\t\tDodgeChance: 5,
\t},
\tAttacks: []CharacterAttacksStruct{
\t\t{
\t\t\tName:       "Lotus Attack",
\t\t\tSpeed:      54,
\t\t\tStunChance: 0,
\t\t\tDamages:    34,
\t\t\tHeal:       0,
\t\t\tEvery:      3,
\t\t\tLastUsed:   -5,
\t\t},
\t\t{
\t\t\tName:       "Blossom Spirit",
\t\t\tSpeed:      13,
\t\t\tStunChance: 40,
\t\t\tDamages:    53,
\t\t\tHeal:       0,
\t\t\tEvery:      4,
\t\t\tLastUsed:   -5,
\t\t},
\t\t{
\t\t\tName:       "Bamboo hit",
\t\t\tSpeed:      32,
\t\t\tStunChance: 0,
\t\t\tDamages:    41,
\t\t\tHeal:       0,
\t\t\tEvery:      3,
\t\t\tLastUsed:   -5,
\t\t},
\t\t{
\t\t\tName:       "Retaliate",
\t\t\tSpeed:      18,
\t\t\tStunChance: 12,
\t\t\tDamages:    34,
\t\t\tHeal:       0,
\t\t\tEvery:      2,
\t\t\tLastUsed:   -5,
\t\t},
\t},
\tSemblancePriority: 1,
\tSemblance: CharacterSemblance{
\t\tEvery: 4,
\t\tMain: func(stats *CharacterStatsStruct, semblance *CharacterSemblance) (d CharacterSemblanceUsed) {
\t\t\td.Damage = 55
\t\t\treturn
\t\t},
\t\tCustomData: make(map[string]interface{}),
\t\tDesc:       "Deals more damage than a normal ability.",
\t},
}
'''


class TestParseV2Char(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory()
        chars = Path(cls.tmp.name) / "characters"
        chars.mkdir()
        (chars / "SampleCharacter.go").write_text(SAMPLE_GO)
        (chars / "Loader.go").write_text("package chars\n")
        cls.bases, cls.editions = pa.parse_v2_repo(Path(cls.tmp.name))
        cls.char = cls.bases["SampleCharacter"]

    @classmethod
    def tearDownClass(cls):
        cls.tmp.cleanup()

    def test_repo_skips_loader(self):
        self.assertEqual(list(self.bases), ["SampleCharacter"])
        self.assertEqual(self.editions, {})

    def test_identity_and_stats(self):
        self.assertEqual(self.char["name"], "Sample Character")
        self.assertEqual(self.char["category"], "Test Team")
        self.assertEqual(self.char["priority"], 1)
        self.assertEqual(self.char["stats"], {"Health": 175, "Armor": 25, "Damage": 40,
                                              "Healing": 10, "DodgeChance": 5})

    def test_attacks(self):
        self.assertEqual(len(self.char["attacks"]), 4)
        first = self.char["attacks"][0]
        self.assertEqual(first, {"name": "Lotus Attack", "speed": 54, "stun": 0,
                                 "damages": 34, "heal": 0, "every": 3})

    def test_semblance(self):
        semb = self.char["semblance"]
        self.assertEqual(semb["every"], 4)
        self.assertEqual(semb["desc"], "Deals more damage than a normal ability.")
        constants, other = pa.semblance_parts(semb["body"])
        self.assertEqual(constants, {"Damage": 55})
        self.assertEqual(other, [])

    def test_port_card(self):
        card = {"id": "sample-character", "name": "Sample Character", "team": "Test Team",
                "categories": ["Test Team"], "base_stats": {"health": 175, "armor": 25,
                                                            "damage": 40, "healing": 10, "speed": 5},
                "variants": []}
        flags = pa.port_card(card, self.char)
        self.assertFalse(flags["padded"])
        self.assertFalse(flags["freed"])
        self.assertFalse(flags["deduped"])
        self.assertIsNone(flags["todo"])
        self.assertEqual(card["base_stats"]["aura"], 88)
        self.assertEqual([a["id"] for a in card["attacks"]],
                         ["lotus_attack", "blossom_spirit", "bamboo_hit", "retaliate"])
        self.assertEqual(card["attacks"][0]["power"], 85)
        self.assertEqual(card["attacks"][0]["cooldown"], 2)
        self.assertEqual(card["attacks"][3]["cooldown"], 0)
        self.assertEqual(card["semblance"]["name"], "Sample's Semblance")
        self.assertEqual(card["semblance"]["aura_cost"], 60)
        self.assertEqual(card["semblance"]["speed"], 10)
        self.assertEqual(card["semblance"]["power"], 138)
        self.assertEqual(card["semblance"]["desc"], "Deals more damage than a normal ability.")


class TestYAMLSubset(unittest.TestCase):
    def test_parse_and_emit_round_trip(self):
        text = (
            'id: an-ren\n'
            'name: An Ren\n'
            'type: character\n'
            'team: ""\n'
            'categories: [Parenting Team, Summer]\n'
            'base_stats:\n'
            '  health: 175\n'
            '  aura: 88\n'
            '  armor: 25\n'
            'variants:\n'
            '- id: an-ren/summer\n'
            '  name: An Ren Summer Edition\n'
            '  categories: [Parenting Team, Summer]\n'
            '  base_stats:\n'
            '    health: 180\n'
            '    aura: 90\n'
        )
        card = pa.parse_yaml_subset(text)
        self.assertEqual(card["id"], "an-ren")
        self.assertEqual(card["team"], "")
        self.assertEqual(card["categories"], ["Parenting Team", "Summer"])
        self.assertEqual(card["base_stats"], {"health": 175, "aura": 88, "armor": 25})
        self.assertEqual(card["variants"][0]["base_stats"], {"health": 180, "aura": 90})
        emitted = pa.emit_card({
            "id": card["id"], "name": card["name"], "team": card["team"],
            "categories": card["categories"], "base_stats": card["base_stats"],
            "variants": card["variants"],
        })
        self.assertEqual(pa.parse_yaml_subset(emitted), card)

    def test_parse_quoted_and_flow_values(self):
        card = pa.parse_yaml_subset(
            'name: "???"\n'
            'desc: "Say: \\"hello\\""\n'
            'effects:\n'
            '  - { status: guard, target: self, strength: 40, turns: 1 }\n')
        self.assertEqual(card["name"], "???")
        self.assertEqual(card["desc"], 'Say: "hello"')
        self.assertEqual(card["effects"], [{"status": "guard", "target": "self",
                                            "strength": 40, "turns": 1}])


if __name__ == "__main__":
    unittest.main()

#!/usr/bin/env python3
"""Unit tests for the v1 dump -> veterans CSV extraction in extract_veterans.py.

Everything here is synthetic: the dump, the card files and the Discord ids
never come from real v1 data.
"""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import extract_veterans as ev


# A synthetic pg_dump: two COPY blocks whose column orders deliberately
# differ, so the parser has to read the header and not count positions.
DUMP = """\
--
-- PostgreSQL database dump
--

SET statement_timeout = 0;

COPY public.players (discord_id, id, name) FROM stdin;
100000000000000001\t1\tAlice
100000000000000002\t2\tBob
100000000000000003\t3\tCarol
\\.

COPY public.characters (lvl, player_id, rarity, name, xp) FROM stdin;
90\t1\t5\tRuby Rose\t1234
10\t1\t1\tBeowolf\t5
50\t2\t3\tRuby Rose\t400
75\t2\t4\tBeowolf\t900
\\.

--
-- PostgreSQL database dump complete
--
"""


def write_cards(tmp_path):
    """Two card files: Ruby Rose (Team RWBY, plus a variant) and a Grimm."""
    cards = tmp_path / "cards"
    cards.mkdir()
    (cards / "ruby.yaml").write_text(
        "id: ruby\n"
        "name: Ruby Rose\n"
        "type: character\n"
        "categories: [Team RWBY]\n"
        "variants:\n"
        "  - id: ruby/summer\n"
        "    name: Ruby Rose Summer Edition\n"
        "    categories: [Team RWBY, Summer]\n"
    )
    (cards / "beowolf.yml").write_text(
        "id: beowolf\n"
        "name: Beowolf\n"
        "type: grimm\n"
        "categories: []\n"
    )
    return cards


def read_csv(path):
    lines = path.read_text().splitlines()
    return [tuple(line.split(",")) for line in lines]


def test_team_card_on_top(tmp_path):
    """The highest-level card is a team character: that set, name's first word."""
    csv = tmp_path / "veterans.csv"
    ev.run_extraction(DUMP, write_cards(tmp_path), csv)

    rows = read_csv(csv)
    assert rows[0] == ("discord_id", "set_id", "card_name")
    assert ("100000000000000001", "Team RWBY", "Ruby") in rows


def test_non_team_card_on_top(tmp_path):
    """The top card is a Grimm: a random main set, no name, stable on rerun."""
    csv = tmp_path / "veterans.csv"
    cards = write_cards(tmp_path)
    ev.run_extraction(DUMP, cards, csv)
    first = read_csv(csv)

    row = next(row for row in first if row[0] == "100000000000000002")
    assert row[1] in ev.MainSets
    assert row[2] == ""

    csv2 = tmp_path / "veterans-again.csv"
    ev.run_extraction(DUMP, cards, csv2)
    row2 = next(row for row in read_csv(csv2) if row[0] == "100000000000000002")
    assert row2 == row


def test_player_without_characters_absent(tmp_path):
    """A player who owns no card is not in the CSV at all."""
    csv = tmp_path / "veterans.csv"
    ev.run_extraction(DUMP, write_cards(tmp_path), csv)

    rows = read_csv(csv)
    assert rows[0] == ("discord_id", "set_id", "card_name")
    assert len(rows) == 3  # header + Alice + Bob
    assert all(row[0] != "100000000000000003" for row in rows)


def test_top_card_tie_breaks(tmp_path):
    """Same level: higher rarity wins; same rarity: more xp wins."""
    dump = DUMP.replace(
        "100000000000000003\t3\tCarol\n",
        "100000000000000004\t3\tDave\n",
    ).replace(
        "50\t2\t3\tRuby Rose\t400\n",
        "50\t3\t3\tRuby Rose\t100\n50\t3\t2\tBeowolf\t500\n50\t3\t3\tJaune Arc\t900\n",
    )
    cards = write_cards(tmp_path)
    (cards / "jaune.yaml").write_text(
        "id: jaune\nname: Jaune Arc\ntype: character\ncategories: [Team JNPR]\n"
    )

    csv = tmp_path / "veterans.csv"
    ev.run_extraction(dump, cards, csv)
    rows = read_csv(csv)

    # Ruby Rose (lvl 50, rarity 3, xp 100) and Jaune Arc (lvl 50, rarity 3,
    # xp 900) tie on lvl and rarity; the xp breaks it, so Dave's row is
    # Team JNPR with Jaune's first name.
    assert ("100000000000000004", "Team JNPR", "Jaune") in rows
    assert not any(row[0] == "100000000000000004" and row[2] == "Ruby" for row in rows)


def test_name_match_is_case_insensitive(tmp_path):
    """The v1 name matches the v3 card whatever its case; the stored name stays verbatim."""
    dump = """\
COPY public.players (id, discord_id) FROM stdin;
7\t100000000000000007
\\.

COPY public.characters (player_id, name, lvl, xp, rarity) FROM stdin;
7\trUBY rOSE\t90\t1\t5
\\.
"""
    csv = tmp_path / "veterans.csv"
    ev.run_extraction(dump, write_cards(tmp_path), csv)

    rows = read_csv(csv)
    assert ("100000000000000007", "Team RWBY", "rUBY") in rows


def test_characters_may_carry_discord_id_directly(tmp_path):
    """When the characters block links by discord_id, no join is needed."""
    dump = """\
COPY public.players (id, discord_id) FROM stdin;
7\t100000000000000007
\\.

COPY public.characters (discord_id, name, lvl, xp, rarity) FROM stdin;
100000000000000007\tRuby Rose\t90\t1\t5
\\.
"""
    csv = tmp_path / "veterans.csv"
    ev.run_extraction(dump, write_cards(tmp_path), csv)

    rows = read_csv(csv)
    assert ("100000000000000007", "Team RWBY", "Ruby") in rows


def test_variant_name_matches(tmp_path):
    """A v1 name equal to a variant's name finds that variant's categories."""
    dump = DUMP.replace("90\t1\t5\tRuby Rose\t1234", "90\t1\t5\tRuby Rose Summer Edition\t1234")
    csv = tmp_path / "veterans.csv"
    ev.run_extraction(dump, write_cards(tmp_path), csv)

    rows = read_csv(csv)
    assert ("100000000000000001", "Team RWBY", "Ruby") in rows

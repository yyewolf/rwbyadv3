#!/usr/bin/env python3
"""Extract the veteran list from the v1 pg_dump and write the import CSV.

Usage: python3 scripts/extract_veterans.py DUMP CARDS_DIR OUT_CSV

Reads the dump's `COPY public.players (...)` and `COPY public.characters
(...)` blocks by their column header (no Postgres needed) and the v3 card
yaml, and writes a discord_id,set_id,card_name row for every v1 player who
owns at least one character:

  - their top card is the character with the highest lvl, ties broken by
    higher rarity then more xp;
  - a v3 card whose name equals the v1 name (case-insensitive, base cards
    and variants under CARDS_DIR) and whose categories contain a main team
    pins that set, with the v1 name's first word as card_name;
  - otherwise one of the three main sets is picked at random, seeded by the
    Discord id so reruns are stable, and card_name stays empty.

Prints counts only, never an id. The real dump must never leave the owner's
machine; the tests in test_extract_veterans.py run on a synthetic one.
"""

import csv
import random
import re
import sys
from pathlib import Path

import yaml

# MainSets mirrors internal/veterans: the sets the pack's special box rolls
# from, and the first one present in a card's categories wins.
MainSets = ["Team RWBY", "Team JNPR", "Team STRQ"]

COPY_RE = re.compile(r"^COPY\s+public\.(\w+)\s*\(([^)]*)\)\s*FROM stdin;")

COPY_ESCAPES = {"b": "\b", "f": "\f", "n": "\n", "r": "\r", "t": "\t", "v": "\v", "\\": "\\"}


# ---------------------------------------------------------------- dump parsing

def iter_copy_blocks(text):
    """Yield (table, columns, rows) for each COPY public.* FROM stdin block.

    Columns come from the block's header, in order; rows are the raw
    tab-separated lines up to the terminator, still escaped.
    """
    lines = text.splitlines()
    i = 0
    while i < len(lines):
        m = COPY_RE.match(lines[i])
        if not m:
            i += 1
            continue
        table, columns = m.group(1), [c.strip() for c in m.group(2).split(",")]
        rows, i = [], i + 1
        while i < len(lines) and lines[i] != "\\.":
            rows.append(lines[i])
            i += 1
        yield table, columns, rows
        i += 1  # past the \. terminator


def unescape(value):
    """Decode one COPY text-format field; \\N is NULL."""
    if value == r"\N":
        return None
    out, i = [], 0
    while i < len(value):
        c = value[i]
        if c == "\\" and i + 1 < len(value):
            out.append(COPY_ESCAPES.get(value[i + 1], value[i + 1]))
            i += 2
        else:
            out.append(c)
            i += 1
    return "".join(out)


def column_index(columns, name):
    try:
        return [c.lower() for c in columns].index(name)
    except ValueError:
        return None


def parse_rows(columns, raw_rows, table):
    """Turn raw COPY lines into dicts, checking each row's field count."""
    for line in raw_rows:
        fields = line.split("\t")
        if len(fields) != len(columns):
            raise ValueError(
                f"the public.{table} block has a row with {len(fields)} fields, want {len(columns)}"
            )
        yield dict(zip(columns, (unescape(f) for f in fields)))


# ---------------------------------------------------------------- v3 card yaml

def load_cards(cards_dir):
    """Map every card name (lowercased) to its categories.

    Base cards and their variants, over all .yml/.yaml files under
    cards_dir, matching how internal/cards.LoadCards reads the folder. A
    variant's categories replace the base's only when it sets some; an
    empty list inherits, like cards.doVariants.
    """
    by_name = {}
    for path in sorted(cards_dir.rglob("*")):
        if path.suffix not in (".yml", ".yaml"):
            continue
        doc = yaml.safe_load(path.read_text(encoding="utf-8"))
        if not isinstance(doc, dict):
            continue
        base_cats = set(doc.get("categories") or [])
        cards = [(doc.get("name"), base_cats)]
        for variant in doc.get("variants") or []:
            if not isinstance(variant, dict):
                continue
            cats = variant.get("categories") or base_cats
            cards.append((variant.get("name"), set(cats)))
        for name, cats in cards:
            if name:
                by_name.setdefault(name.lower(), cats)
    return by_name


# ---------------------------------------------------------------- extraction

def extract(dump_text, cards_dir):
    """Return (players_total, rows) with one (discord_id, set_id, card_name)
    row per v1 player who owns at least one character."""
    cards_by_name = load_cards(Path(cards_dir))

    # One scan collects the players; character blocks are kept raw because
    # they may appear before the players block they join to.
    player_total = 0
    discord_ids = {}  # players.id -> players.discord_id
    character_blocks = []  # (columns, raw_rows)

    for table, columns, raw_rows in iter_copy_blocks(dump_text):
        if table == "players":
            id_i, did_i = column_index(columns, "id"), column_index(columns, "discord_id")
            if id_i is None or did_i is None:
                raise ValueError("the public.players block needs id and discord_id columns")
            for row in parse_rows(columns, raw_rows, table):
                player_total += 1
                discord_ids[row["id"]] = row["discord_id"]
        elif table == "characters":
            character_blocks.append((columns, raw_rows))

    characters = []  # (discord_id, name, lvl, rarity, xp)
    for columns, raw_rows in character_blocks:
        name_i = column_index(columns, "name")
        if name_i is None:
            raise ValueError("the public.characters block needs a name column")
        stats = {}
        for key in ("lvl", "rarity", "xp"):
            i = column_index(columns, key)
            if i is None:
                raise ValueError(f"the public.characters block needs a {key} column")
            stats[key] = i
        direct_i, join_i = column_index(columns, "discord_id"), column_index(columns, "player_id")
        if direct_i is None and join_i is None:
            raise ValueError("the public.characters block links to players by neither discord_id nor player_id")

        for row in parse_rows(columns, raw_rows, table):
            if direct_i is not None:
                did = row[columns[direct_i]]
            else:
                did = discord_ids.get(row[columns[join_i]])
                if did is None:
                    continue  # a character of a player the dump doesn't list
            characters.append((
                did,
                row[columns[name_i]],
                int(row[columns[stats["lvl"]]] or 0),
                int(row[columns[stats["rarity"]]] or 0),
                int(row[columns[stats["xp"]]] or 0),
            ))

    top = {}  # discord_id -> (lvl, rarity, xp, name)
    for did, name, lvl, rarity, xp in characters:
        if did is None:
            continue
        if did not in top or (lvl, rarity, xp) > top[did][:3]:
            top[did] = (lvl, rarity, xp, name)

    rows = []
    for did in sorted(top, key=int):
        name = top[did][3] or ""
        cats = cards_by_name.get(name.lower())
        main = next((s for s in MainSets if cats and s in cats), None)
        if main:
            words = name.split()
            rows.append((did, main, words[0] if words else ""))
        else:
            rows.append((did, random.Random(int(did)).choice(MainSets), ""))
    return player_total, rows


def run_extraction(dump_text, cards_dir, out_csv):
    """Run one extraction and write the import CSV; returns (players_total, rows)."""
    players_total, rows = extract(dump_text, cards_dir)
    with open(out_csv, "w", newline="", encoding="utf-8") as f:
        writer = csv.writer(f)
        writer.writerow(("discord_id", "set_id", "card_name"))
        writer.writerows(rows)
    return players_total, rows


def main(argv):
    if len(argv) != 4:
        print("usage: extract_veterans.py DUMP CARDS_DIR OUT_CSV", file=sys.stderr)
        return 2
    players_total, rows = run_extraction(
        Path(argv[1]).read_text(encoding="utf-8"), Path(argv[2]), argv[3]
    )
    print(f"players: {players_total}")
    print(f"veterans: {len(rows)}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))

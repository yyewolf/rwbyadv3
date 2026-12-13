#!/usr/bin/env python3
"""Port the v2 Grimm (RWBY-Adventuresv2/grimms/*.go) into type: grimm cards.

Writes one YAML card per Grimm in cards/yml/<id>.yaml, using the same mapping
as the character importer: base stats with an aura of half health, power =
round(1.6 x Damages) clamped 20..150, cooldown = Every - 1 from Every 3, the
Special's Main mapped like a character semblance, and v3 speed = v2
DodgeChance. Every Grimm carries team Grimm and its v2 Category alongside the
Grimm category. Grimm art is copied from
main/static/database/grimms/<Name>/Default.png to cards/img/<id>/battle.png
when that file exists, and a 128x128 icon.webp is derived from the same art
(every card must resolve one, like the characters'; v2's Default_Icon.webp is
an unfetched git-lfs pointer, so the coordinator may replace these later).

Spec: docs/superpowers/specs/2026-12-13-grimm-arenas-missions-design.md, "1.
Grimm cards". Stdlib only; reuses the port_attacks.py mapping helpers. Pillow,
when installed, is used for the icons.
"""

import argparse
import os
import re
import shutil
import sys
from pathlib import Path

from port_attacks import (
    STRIKE,
    _brace_block,
    aura_cost_of,
    aura_of,
    cooldown_of,
    ensure_free_attack,
    heal_of,
    pick_attacks,
    power_of,
    semblance_parts,
    semblance_speed,
    semblance_yaml,
    unique_attack_ids,
    yaml_scalar,
)


# ------------------------------------------------------------- v2 parser

def grimm_id(stem):
    """v2 file name (Snake_Case) -> card id (kebab-case)."""
    return stem.lower().replace("_", "-")


def parse_v2_grimm(path):
    """Parse one grimms/*.go file into plain data, or None for non-cards."""
    text = path.read_text()
    if "GrimmStruct{" not in text:
        return None

    def stri(scope, field):
        m = re.search(r'\b%s:\s*"((?:[^"\\]|\\.)*)"' % field, scope)
        return m.group(1).replace('\\"', '"') if m else ""

    def integer(scope, field, default=0):
        m = re.search(r"\b%s:\s*(-?\d+)" % field, scope)
        return int(m.group(1)) if m else default

    stats = {}
    m = re.search(r"Stats:\s*GrimmStatsStruct\{(.*?)\n\t\}", text, re.S)
    if m:
        for field in ("Health", "Armor", "Damage", "Healing", "DodgeChance"):
            stats[field] = integer(m.group(1), field)

    attacks = []
    m = re.search(r"Attacks:\s*\[\]GrimmAttacksStruct\{(.*?)\n\t\},", text, re.S)
    if m:
        for blk in re.findall(r"\{(.*?)\}", m.group(1), re.S):
            attacks.append({
                "name": stri(blk, "Name"),
                "speed": integer(blk, "Speed"),
                "stun": integer(blk, "StunChance"),
                "damages": integer(blk, "Damages"),
                "heal": integer(blk, "Heal"),
                "every": integer(blk, "Every"),
            })

    semblance = None
    m = re.search(r"Special:\s*GrimmSpe\{(.*?)\n\t\},", text, re.S)
    if m:
        scope = m.group(1)
        fn = re.search(r"Main:\s*func", scope)
        body = _brace_block(scope, fn.start()) if fn else ""
        semblance = {
            "every": integer(scope, "Every"),
            "desc": stri(scope, "Desc"),
            "body": body,
        }

    return {
        "stem": path.stem,
        "name": stri(text, "Name"),
        "category": stri(text, "Category"),
        "stats": stats,
        "attacks": attacks,
        "priority": integer(text, "SpePriority"),
        "semblance": semblance,
    }


def parse_v2_repo(v2dir):
    """Parse grimms/*.go into {stem: grimm}, skipping Loader.go and Spe.go."""
    grimms = {}
    for path in sorted((v2dir / "grimms").glob("*.go")):
        if path.name in ("Loader.go", "Spe.go"):
            continue
        grimm = parse_v2_grimm(path)
        if grimm is None:
            continue
        grimms[path.stem] = grimm
    return grimms


# ----------------------------------------------------------- card model

def grimm_card(stem, grimm):
    """Build one grimm card dict from a parsed v2 Grimm."""
    stats = grimm["stats"]
    base_stats = {
        "health": stats.get("Health", 0),
        "aura": aura_of(stats.get("Health", 0)),
        "armor": stats.get("Armor", 0),
        "damage": stats.get("Damage", 0),
        "healing": stats.get("Healing", 0),
        "speed": stats.get("DodgeChance", 0),  # v3 speed == v2 DodgeChance
    }

    attacks = [dict(a) for a in grimm["attacks"]]
    kept, strike_count = pick_attacks(attacks)
    freed = strike_count == 0 and ensure_free_attack(kept)
    mapped = [
        {
            "name": a["name"],
            "power": power_of(a["damages"]),
            "speed": a["speed"],
            "stun": a["stun"],
            "heal": heal_of(a["heal"]),
            "cooldown": cooldown_of(a["every"]),
        }
        for a in kept
    ]
    for _ in range(strike_count):
        mapped.append({**STRIKE, "stun": 0, "heal": 0, "cooldown": 0})
    ids = unique_attack_ids(a["name"] for a in mapped)
    card_attacks = [dict(a, id=cid) for a, cid in zip(mapped, ids)]

    semb = grimm["semblance"] or {}
    constants, other = semblance_parts(semb.get("body", ""))
    fields, todo = semblance_yaml(constants, other)
    semblance = {
        "name": f"{grimm['name'].split()[0]}'s Semblance",
        "desc": semb.get("desc", ""),
        "aura_cost": aura_cost_of(semb.get("every", 0)),
        "speed": semblance_speed(grimm["priority"]),
        "todo": todo,
        **fields,
    }

    return {
        "id": grimm_id(stem),
        "name": grimm["name"],
        "type": "grimm",
        "team": "Grimm",
        "categories": ["Grimm"] + ([grimm["category"]] if grimm["category"] else []),
        "base_stats": base_stats,
        "attacks": card_attacks,
        "semblance": semblance,
        "flags": {"freed": bool(freed), "padded": strike_count > 0, "todo": todo},
    }


def emit_grimm_card(card):
    """Render a grimm card dict to YAML in the repo's existing style."""
    lines = [
        f"id: {card['id']}",
        f"name: {yaml_scalar(card['name'])}",
        "type: grimm",
        f"team: {yaml_scalar(card['team'])}",
        "categories: [" + ", ".join(yaml_scalar(c) for c in card["categories"]) + "]",
        "base_stats:",
    ]
    for key, value in card["base_stats"].items():
        lines.append(f"  {key}: {value}")
    lines.append("attacks:")
    for a in card["attacks"]:
        lines.append(f"  - id: {a['id']}")
        lines.append(f"    name: {yaml_scalar(a['name'])}")
        lines.append(f"    power: {a['power']}")
        lines.append(f"    speed: {a['speed']}")
        if a.get("stun"):
            lines.append(f"    stun: {a['stun']}")
        if a.get("heal"):
            lines.append(f"    heal: {a['heal']}")
        if a.get("cooldown"):
            lines.append(f"    cooldown: {a['cooldown']}")
    sb = card["semblance"]
    if sb.get("todo"):
        lines.append(f"# TODO(script): {sb['todo']}")
    lines.append("semblance:")
    lines.append(f"  name: {yaml_scalar(sb['name'])}")
    lines.append(f"  desc: {yaml_scalar(sb['desc'])}")
    lines.append(f"  aura_cost: {sb['aura_cost']}")
    if sb.get("speed"):
        lines.append(f"  speed: {sb['speed']}")
    for field in ("power", "heal", "stun"):
        if sb.get(field):
            lines.append(f"  {field}: {sb[field]}")
    if sb.get("effects"):
        lines.append("  effects:")
        for e in sb["effects"]:
            stat = f", stat: {e['stat']}" if e.get("stat") else ""
            lines.append(f"    - {{ status: {e['status']}, target: {e['target']}{stat},"
                         f" strength: {e['strength']}, turns: {e['turns']} }}")
    return "\n".join(lines) + "\n"


# ------------------------------------------------------------------ main

ICON_SIZE = 128


def icon_from_art(src, dst):
    """Derive a 128x128 square icon.webp from a card's art.

    Returns True when written, False when Pillow is unavailable (the script
    itself stays stdlib-only).
    """
    try:
        from PIL import Image
    except ImportError:
        return False

    art = Image.open(src).convert("RGBA")
    side = min(art.size)
    left = (art.width - side) // 2
    top = (art.height - side) // 2
    art = art.crop((left, top, left + side, top + side))
    art = art.resize((ICON_SIZE, ICON_SIZE), Image.LANCZOS)
    art.save(dst, "WEBP")
    return True


def art_path(v2dir, grimm):
    return v2dir / "main" / "static" / "database" / "grimms" / grimm["name"] / "Default.png"


def port_all(cards_dir, v2dir):
    """Write one grimm card per v2 Grimm, copying its art; returns report data."""
    grimms = parse_v2_repo(v2dir)
    print(f"v2: {len(grimms)} grimms")

    ported, todos, freed, no_art = [], [], [], []
    for stem, grimm in sorted(grimms.items()):
        card = grimm_card(stem, grimm)
        out = cards_dir / "yml" / f"{card['id']}.yaml"
        out.write_text(emit_grimm_card(card))
        ported.append(card["id"])
        print(f"  wrote {out}")

        src = art_path(v2dir, grimm)
        if src.is_file():
            img_dir = cards_dir / "img" / card["id"]
            img_dir.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(src, img_dir / "battle.png")
            print(f"  img: {card['id']}/battle.png")
            if icon_from_art(src, img_dir / "icon.webp"):
                print(f"  img: {card['id']}/icon.webp")
            else:
                print("  img: Pillow unavailable, no icon.webp written")
        else:
            no_art.append(card["id"])
            print(f"  img: {card['id']}: no art at {src}")

        if card["flags"]["todo"]:
            todos.append((card["id"], card["flags"]["todo"]))
        if card["flags"]["freed"]:
            freed.append(card["id"])

    return {"n": len(grimms), "ported": ported, "todos": todos, "freed": freed,
            "no_art": no_art}


def main(argv=None):
    parser = argparse.ArgumentParser(description="Port the v2 Grimm into type: grimm cards")
    parser.add_argument("--cards", required=True, help="cards repo directory containing yml/")
    parser.add_argument("--v2", default=str(Path.home() / "workspace/RWBY-Adventuresv2"),
                        help="RWBY-Adventuresv2 checkout")
    args = parser.parse_args(argv)

    cards_dir = Path(args.cards)
    v2dir = Path(os.path.expanduser(args.v2))
    data = port_all(cards_dir, v2dir)

    print(f"\nported {data['n']} grimms: {', '.join(data['ported'])}")
    if data["freed"]:
        print(f"freed a cooldown to keep a free attack: {', '.join(data['freed'])}")
    for cid, todo in data["todos"]:
        print(f"TODO(script) {cid}: {todo}")
    if data["no_art"]:
        print(f"no art for: {', '.join(data['no_art'])}")


if __name__ == "__main__":
    sys.exit(main())

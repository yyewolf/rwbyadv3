#!/usr/bin/env python3
"""Port the v2 roster's attacks, aura and semblances onto the v3 YAML cards.

Reads RWBY-Adventuresv2/characters/*.go and rewrites the imported YAML cards
in place (base stats only today) with attacks, an aura base stat and a
semblance. Cards already carrying a script (the hand-written ones) are never
touched, and wiki-only cards whose base stats are all zero are removed.

Spec: docs/superpowers/specs/2026-12-13-duels-in-game-design.md, "1. Roster /
Import". Stdlib only.
"""

import argparse
import json
import math
import os
import re
import subprocess
import sys
from pathlib import Path

# filename suffix -> variant slug (same table as scripts/import_characters.py)
EDITIONS = [
    ("SummerV2", "summer-v2"),
    ("Summer", "summer"),
    ("HalloweenV2", "halloween-v2"),
    ("Halloween", "halloween"),
    ("ValentinesDay", "valentines-day"),
    ("ChineseNewYear", "cny"),
    ("CNY", "cny"),
    ("Xmas", "xmas"),
    ("Easter", "easter"),
    ("Birthday", "birthday"),
]

# v2 characters whose v3 card is hand-written and must never be modified
HAND_MADE_IDS = {"ruby", "nora", "adam"}

# power clamp from the spec's mapping table
POWER_MIN, POWER_MAX = 20, 150
# aura_cost = 15 x Semblance.Every, clamped
AURA_COST_MIN, AURA_COST_MAX = 20, 60
# weak generic attack for cards with fewer than 4 v2 attacks (v3 values)
STRIKE = {"name": "Strike", "power": 60, "speed": 10}
# power used when a semblance's Main sets no constant at all (stats mutation
# only): the closest loading approximation; a TODO(script) names the real v2
# behaviour and a hand-written script is a follow-up.
FALLBACK_SEMBLANCE_POWER = 50


# ------------------------------------------------------------------ mapping

def clamp(v, lo, hi):
    return max(lo, min(hi, v))


def round_half_up(x):
    """Round like Go's math.Round: halves away from zero (Python's round is banker's)."""
    return math.floor(x + 0.5) if x >= 0 else math.ceil(x - 0.5)


def power_of(damages):
    """v2 attack damage -> v3 power, clamped 20..150.

    v2 already stores Damages as a percentage of the damage stat, the same
    scale as v3's power, so the only change is a 1.6 balance multiplier for
    v3's doubled effective health pool. Damages of 0 are pure utility attacks
    (heal-only) and keep power 0 instead of being clamped up to a fake
    20-damage hit.
    """
    if damages == 0:
        return 0
    return clamp(round_half_up(1.6 * damages), POWER_MIN, POWER_MAX)


def heal_of(heal):
    """v2 Heal -> v3 heal percentage; both are percentages of the healing
    stat, so it carries over unchanged (0 stays 0)."""
    return heal


def cooldown_of(every):
    """v2 Every (turns between uses) -> v3 cooldown; none below Every 3."""
    return every - 1 if every >= 3 else 0


def aura_of(health):
    """Aura base stat until balance says otherwise: half of health."""
    return round_half_up(0.5 * health)


def aura_cost_of(every):
    return clamp(15 * every, AURA_COST_MIN, AURA_COST_MAX)


def semblance_speed(priority):
    """SemblancePriority -> the semblance's speed; 0 when unset."""
    return priority * 10


def attack_id(name):
    s = re.sub(r"[^a-z0-9]+", "_", name.lower()).strip("_")
    return s or "attack"


def unique_attack_ids(names):
    """Snake-case ids unique within the card; repeats get _2, _3, ..."""
    used, out = set(), []
    for name in names:
        base = attack_id(name)
        cid, n = base, 2
        while cid in used:
            cid = f"{base}_{n}"
            n += 1
        used.add(cid)
        out.append(cid)
    return out


def pick_attacks(attacks):
    """Choose exactly four attacks from v2's list: the highest-damage four in
    their original order. Returns (kept, strike_count); one weak generic
    Strike (v3 power 60, speed 10) per missing attack."""
    if len(attacks) > 4:
        keep = sorted(range(len(attacks)), key=lambda i: (-attacks[i]["damages"], i))[:4]
        kept = [attacks[i] for i in sorted(keep)]
    else:
        kept = list(attacks)
    return kept, 4 - len(kept)


def ensure_free_attack(attacks):
    """Cards need one attack with no aura cost and no cooldown. v2 attacks
    never cost aura, so when every attack has Every >= 3 the weakest attack
    loses its cooldown. Returns True when changed."""
    if all(cooldown_of(a["every"]) > 0 for a in attacks):
        weakest = min(range(len(attacks)), key=lambda i: (attacks[i]["damages"], i))
        attacks[weakest]["every"] = 2
        return True
    return False


# ------------------------------------------------------- semblance bodies

CONST_RE = re.compile(r"\bd\.(Damage|Heal|StunChance)\s*=\s*(-?\d+)\b")


def semblance_parts(body):
    """Split a Main body into constant assignments and everything else.

    Returns ({Damage|Heal|StunChance: value}, [other lines]). A pure body has
    no other lines; a key assigned several times keeps the largest value.
    """
    constants = {}
    other = []
    for raw in body.splitlines():
        line = raw.strip()
        if not line or line == "return":
            continue
        m = CONST_RE.fullmatch(line)
        if m:
            key, value = m.group(1), int(m.group(2))
            constants[key] = max(value, constants.get(key, value))
        else:
            other.append(line)
    return constants, other


def _reset_in(body):
    m = re.search(r'CustomData\["resetIn"\]\s*=\s*(\d+)', body)
    return int(m.group(1)) if m else 1


def todo_summary(constants, other):
    """One-line summary of what a semblance's Main does beyond constants."""
    body = "\n".join(other)
    parts = []
    if 'CustomData["taken"]' in body:
        quarter = bool(re.search(r"/\s*4(\.0)?\b", body))
        parts.append("deals " + ("a quarter of " if quarter else "")
                     + "the damage taken since the last semblance use")
    m = (re.search(r"stats\.Damage\)\s*\*\s*float64\(([\d.]+)\)", body)
         or re.search(r"float64\(([\d.]+)\)\s*\*\s*float64\(stats\.Damage\)", body))
    if m:
        parts.append(f"multiplies the damage stat by {m.group(1)} for {_reset_in(body)} turn(s)")
    if re.search(r"stats\.Armor\s*\+=", body):
        parts.append(f"doubles the armor stat for {_reset_in(body)} turn(s)")
    m = re.search(r"stats\.DodgeChance\s*=\s*(\d+)", body)
    if m:
        parts.append(f"sets the dodge chance to {m.group(1)} for {_reset_in(body)} turn(s)")
    if not parts:
        parts.append("does more than set constants: " + (other[0] if other else "unknown behaviour"))
    prefix = "v2 also " if constants else "v2 "
    return prefix + "; ".join(parts)


def semblance_effects(other):
    """v2 stat mutations in a Main body -> YAML effects on the user.

    v3 has no dodge chance status, so a fixed dodge chance becomes a guard of
    the same strength: the same damage reduction on average, without the
    roll. Statuses count down at the end of every turn, and the semblance
    itself uses up the turn it is cast in, so offensive buffs get one extra
    turn to cover the v2 duration; a guard already protects against the hit
    taken in the casting turn.
    """
    body = "\n".join(other)
    turns = _reset_in(body)
    effects = []
    m = (re.search(r"stats\.Damage\)\s*\*\s*float64\(([\d.]+)\)", body)
         or re.search(r"float64\(([\d.]+)\)\s*\*\s*float64\(stats\.Damage\)", body))
    if m:
        effects.append({"status": "buff", "target": "self", "stat": "damage",
                        "strength": round_half_up((float(m.group(1)) - 1) * 100), "turns": turns + 1})
    if re.search(r"stats\.Armor\s*\+=", body):
        effects.append({"status": "buff", "target": "self", "stat": "armor",
                        "strength": 100, "turns": turns + 1})
    m = re.search(r"stats\.DodgeChance\s*=\s*(\d+)", body)
    if m:
        effects.append({"status": "guard", "target": "self",
                        "strength": int(m.group(1)), "turns": turns})
    return effects


def semblance_yaml(constants, other):
    """Build the YAML semblance fields from a Main body.

    Constants map through the attack formulae (d.Damage scales like attack
    Damages, d.Heal like attack Heal) and stat mutations become effects. Only
    a body with neither (the damage-taken semblances) falls back to a modest
    flat power so the card loads; a TODO(script) marks it for a hand-written
    script.
    """
    effects = semblance_effects(other)
    todo = None
    if other and 'CustomData["taken"]' in "\n".join(other):
        todo = todo_summary(constants, other)
    fields = {}
    if "Damage" in constants:
        fields["power"] = power_of(constants["Damage"])
    elif not constants and not effects:
        fields["power"] = FALLBACK_SEMBLANCE_POWER
    if "Heal" in constants:
        fields["heal"] = heal_of(constants["Heal"])
    if "StunChance" in constants:
        fields["stun"] = constants["StunChance"]
    if effects:
        fields["effects"] = effects
    return fields, todo


# --------------------------------------------------------------- v2 parser

def _brace_block(text, start):
    """Return the text between the first brace at/after `start` and its match."""
    i = text.index("{", start)
    depth, j = 1, i + 1
    while j < len(text) and depth:
        if text[j] == "{":
            depth += 1
        elif text[j] == "}":
            depth -= 1
        j += 1
    return text[i + 1:j - 1]


def parse_v2_char(path):
    """Parse one characters/*.go file into plain data, or None for non-cards."""
    text = path.read_text()
    if "CharacterStruct{" not in text:
        return None

    def stri(scope, field):
        m = re.search(r'\b%s:\s*"((?:[^"\\]|\\.)*)"' % field, scope)
        return m.group(1).replace('\\"', '"') if m else ""

    def integer(scope, field, default=0):
        m = re.search(r"\b%s:\s*(-?\d+)" % field, scope)
        return int(m.group(1)) if m else default

    stats_scope = re.search(r"Stats:\s*CharacterStatsStruct\{(.*?)\n\t\}", text, re.S)
    stats = {}
    if stats_scope:
        for field in ("Health", "Armor", "Damage", "Healing", "DodgeChance"):
            stats[field] = integer(stats_scope.group(1), field)

    attacks = []
    atk_block = re.search(r"Attacks:\s*\[\]CharacterAttacksStruct\{(.*?)\n\t\},", text, re.S)
    if atk_block:
        for blk in re.findall(r"\{(.*?)\}", atk_block.group(1), re.S):
            attacks.append({
                "name": stri(blk, "Name"),
                "speed": integer(blk, "Speed"),
                "stun": integer(blk, "StunChance"),
                "damages": integer(blk, "Damages"),
                "heal": integer(blk, "Heal"),
                "every": integer(blk, "Every"),
            })

    semblance = None
    semb_scope = re.search(r"Semblance:\s*CharacterSemblance\{(.*?)\n\t\},", text, re.S)
    if semb_scope:
        scope = semb_scope.group(1)
        m = re.search(r"Main:\s*func", scope)
        body = _brace_block(scope, m.start()) if m else ""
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
        "priority": integer(text, "SemblancePriority"),
        "semblance": semblance,
    }


def parse_v2_repo(v2dir):
    """Parse characters/*.go into ({stem: char}, {base_stem: [edition chars]})."""
    bases, editions = {}, {}
    for path in sorted((v2dir / "characters").glob("*.go")):
        if path.name == "Loader.go":
            continue
        char = parse_v2_char(path)
        if char is None:
            continue
        stem = path.stem
        base_stem = stem
        for suffix, _slug in EDITIONS:
            if stem.endswith(suffix) and stem[: -len(suffix)]:
                base_stem = stem[: -len(suffix)]
                break
        if base_stem == stem:
            bases[stem] = char
        else:
            editions.setdefault(base_stem, []).append(char)
    return bases, editions


# ------------------------------------------------------- YAML subset I/O

def _scalar(s):
    s = s.strip()
    if len(s) >= 2 and s[0] in "'\"" and s.endswith(s[0]):
        return s[1:-1].replace('\\"', '"') if s[0] == '"' else s[1:-1].replace("''", "'")
    if re.fullmatch(r"-?\d+", s):
        return int(s)
    if s in ("true", "false"):
        return s == "true"
    return s


def _split_flow(s):
    parts, depth, buf, quote = [], 0, [], None
    for ch in s:
        if quote:
            buf.append(ch)
            if ch == quote:
                quote = None
            continue
        if ch in "'\"":
            quote = ch
            buf.append(ch)
            continue
        if ch in "[{":
            depth += 1
        elif ch in "]}":
            depth -= 1
        elif ch == "," and depth == 0:
            parts.append("".join(buf).strip())
            buf = []
            continue
        buf.append(ch)
    tail = "".join(buf).strip()
    if tail:
        parts.append(tail)
    return parts


def _flow_value(s):
    s = s.strip()
    if s.startswith("[") and s.endswith("]"):
        return [_flow_value(x) for x in _split_flow(s[1:-1])]
    if s.startswith("{") and s.endswith("}"):
        out = {}
        for part in _split_flow(s[1:-1]):
            key, _, value = part.partition(":")
            out[_scalar(key)] = _flow_value(value)
        return out
    return _scalar(s)


def parse_yaml_subset(text):
    """Parse the small YAML subset these card files use into plain dicts/lists."""
    items = []
    for line in text.splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        items.append((len(line) - len(line.lstrip(" ")), stripped))
    pos = 0

    def parse_node(indent):
        nonlocal pos
        if pos >= len(items):
            return None
        first_indent, first = items[pos]
        if first_indent < indent:
            return None
        if first.startswith("- "):
            seq = []
            while pos < len(items):
                ind, ln = items[pos]
                if ind != first_indent or not ln.startswith("- "):
                    break
                pos += 1
                rest = ln[2:]
                key, sep, value = rest.partition(":")
                if sep and not rest.startswith(("[", "{")):
                    entry = {}
                    value = value.strip()
                    if value:
                        entry[key] = _flow_value(value)
                    else:
                        nxt = items[pos] if pos < len(items) else (indent, "")
                        if nxt[1].startswith("- ") and nxt[0] >= ind:
                            entry[key] = parse_node(nxt[0])
                        else:
                            entry[key] = parse_node(ind + 1)
                    while pos < len(items):
                        ind2, ln2 = items[pos]
                        if ind2 != ind + 2 or ln2.startswith("- "):
                            break
                        k2, sep2, v2 = ln2.partition(":")
                        v2 = v2.strip()
                        pos += 1
                        if sep2 and v2:
                            entry[k2] = _flow_value(v2)
                        elif sep2:
                            entry[k2] = parse_node(ind2 + 1)
                    seq.append(entry)
                else:
                    seq.append(_flow_value(rest))
            return seq
        mapping = {}
        while pos < len(items):
            ind, ln = items[pos]
            if ind != first_indent or ln.startswith("- "):
                break
            key, sep, value = ln.partition(":")
            value = value.strip()
            pos += 1
            if sep and value:
                mapping[key] = _flow_value(value)
            elif sep:
                nxt = items[pos] if pos < len(items) else (indent, "")
                if nxt[1].startswith("- ") and nxt[0] >= ind:
                    mapping[key] = parse_node(nxt[0])
                else:
                    mapping[key] = parse_node(ind + 1)
        return mapping

    return parse_node(0)


def yaml_scalar(s):
    if s == "":
        return '""'
    if re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 \-\(\)',\.\&!?/]*", s) and ": " not in s and " #" not in s:
        return s
    return json.dumps(s, ensure_ascii=False)


def emit_card(card):
    """Render a card dict back to YAML in the repo's existing style."""
    lines = [
        f"id: {card['id']}",
        f"name: {yaml_scalar(card['name'])}",
        "type: character",
        f"team: {yaml_scalar(card['team'])}",
        "categories: [" + ", ".join(yaml_scalar(c) for c in card["categories"]) + "]",
        "base_stats:",
    ]
    for key, value in card["base_stats"].items():
        lines.append(f"  {key}: {value}")
    if card.get("attacks"):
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
    if card.get("semblance"):
        if card["semblance"].get("todo"):
            lines.append(f"# TODO(script): {card['semblance']['todo']}")
        sb = card["semblance"]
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
    if card.get("state"):
        lines.append("state:")
        for key, value in card["state"].items():
            lines.append(f"  {key}: {yaml_scalar(value) if isinstance(value, str) else value}")
    for i, v in enumerate(card.get("variants", [])):
        if i == 0:
            lines.append("variants:")
        lines.append(f"- id: {v['id']}")
        lines.append(f"  name: {yaml_scalar(v['name'])}")
        lines.append("  categories: [" + ", ".join(yaml_scalar(c) for c in v["categories"]) + "]")
        if v.get("base_stats"):
            lines.append("  base_stats:")
            for key, value in v["base_stats"].items():
                lines.append(f"    {key}: {value}")
    return "\n".join(lines) + "\n"


# ------------------------------------------------------------- card model

def load_card(path):
    data = parse_yaml_subset(path.read_text())
    return {
        "id": data.get("id", path.stem),
        "name": data.get("name", ""),
        "type": data.get("type", "character"),
        "team": data.get("team", ""),
        "categories": data.get("categories", []) or [],
        "base_stats": data.get("base_stats", {}) or {},
        "attacks": data.get("attacks"),
        "semblance": data.get("semblance"),
        "state": data.get("state"),
        "variants": data.get("variants", []) or [],
        "has_script": "script" in data,
    }


def add_aura(base_stats, health):
    """Insert aura (half of health) right after health, keeping the order."""
    out = {}
    inserted = False
    for key, value in base_stats.items():
        out[key] = value
        if key == "health" and not inserted:
            out["aura"] = aura_of(health)
            inserted = True
    if not inserted:
        out["aura"] = aura_of(health)
    return out


def port_card(card, v2char):
    """Rewrite one card dict with v2 attacks, aura and semblance.

    Returns flags for the report: padded, freed (a cooldown was dropped to
    keep a free attack), deduped (v2 had duplicate attack names) and todo.
    """
    stats = v2char["stats"]
    card["base_stats"] = add_aura(card["base_stats"], stats.get("Health", 0))

    attacks = [dict(a) for a in v2char["attacks"]]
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

    raw_ids = [attack_id(a["name"]) for a in mapped]
    ids = unique_attack_ids(a["name"] for a in mapped)
    card["attacks"] = [dict(a, id=cid) for a, cid in zip(mapped, ids)]

    semb = v2char["semblance"] or {}
    constants, other = semblance_parts(semb.get("body", ""))
    fields, todo = semblance_yaml(constants, other)
    existing = card["semblance"] if isinstance(card.get("semblance"), dict) else {}
    card["semblance"] = {
        "name": existing.get("name") or f"{card['name'].split()[0]}'s Semblance",
        "desc": semb.get("desc", ""),
        "aura_cost": aura_cost_of(semb.get("every", 0)),
        "speed": semblance_speed(v2char["priority"]),
        "todo": todo,
        **fields,
    }

    return {
        "padded": strike_count > 0,
        "freed": bool(freed),
        "deduped": len(set(raw_ids)) != len(raw_ids),
        "todo": todo,
    }


def variant_aura(card, editions):
    """Give variant base_stats blocks their own aura and collect edition
    attack diffs. Variants whose v2 edition changed the attack set still
    inherit the parent's attacks: the engine merges variant attacks by id and
    cannot replace the parent's set, so the diff is reported instead."""
    notes = []
    for variant in card["variants"]:
        slug = variant["id"].split("/", 1)[-1]
        edition = next((e for e in editions if e["slug"] == slug), None)
        if variant.get("base_stats"):
            variant["base_stats"] = add_aura(variant["base_stats"], variant["base_stats"].get("health", 0))
        if edition is None:
            continue
        key = lambda a: (a["name"], a["speed"], a["stun"], a["damages"], a["heal"], a["every"])
        if sorted(map(key, edition["attacks"])) != sorted(map(key, edition["parent_attacks"])):
            notes.append(variant["id"])
    return notes


# ------------------------------------------------------------------ main

def git(cwd, *args):
    return subprocess.run(["git", "-C", str(cwd), *args], check=True,
                          capture_output=True, text=True)


def port_all(cards_dir, v2dir):
    """Rewrite every imported card; returns the collected report data."""
    yml_dir = cards_dir / "yml"
    bases, editions_map = parse_v2_repo(v2dir)
    print(f"v2: {len(bases)} base characters, {sum(len(v) for v in editions_map.values())} edition files")

    cards, hand_made = {}, []
    for path in sorted(yml_dir.glob("*.yaml")):
        card = load_card(path)
        if card["has_script"]:
            hand_made.append(card["id"])
            continue
        cards[card["id"]] = {"path": path, "card": card}
    by_name = {c["card"]["name"].lower(): cid for cid, c in cards.items()}

    ported, padded, todos, freed, deduped, attack_diffs, unported = [], [], [], [], [], [], []
    for stem, char in sorted(bases.items()):
        cid = by_name.get(char["name"].lower())
        if cid is None:
            unported.append(char["name"])
            print(f"  unported: {char['name']} (no imported card)")
            continue
        entry = cards[cid]
        flags = port_card(entry["card"], char)
        eds = [{"slug": slug, "attacks": e["attacks"], "parent_attacks": char["attacks"]}
               for suffix, slug in EDITIONS
               for e in editions_map.get(stem, []) if e["stem"].endswith(suffix)]
        diffs = variant_aura(entry["card"], eds)
        if diffs:
            attack_diffs.append((cid, diffs))
        if flags["todo"]:
            todos.append((cid, flags["todo"]))
        if flags["padded"]:
            padded.append(cid)
        if flags["freed"]:
            freed.append(cid)
        if flags["deduped"]:
            deduped.append(cid)
        entry["path"].write_text(emit_card(entry["card"]))
        ported.append(cid)

    removed = []
    for cid, entry in sorted(cards.items()):
        values = list(entry["card"]["base_stats"].values())
        if values and all(v == 0 for v in values):
            removed.append((cid, entry["path"]))
    if removed:
        paths = [str(p.relative_to(cards_dir)) for _cid, p in removed]
        for cid, path in removed:
            img = cards_dir / "img" / cid
            if img.is_dir():
                paths.append(str(img.relative_to(cards_dir)))
        git(cards_dir, "rm", "-q", "-r", "--", *paths)

    return {
        "n_v2": len(bases),
        "ported": ported,
        "hand_made": hand_made,
        "removed": [cid for cid, _ in removed],
        "padded": padded,
        "todos": todos,
        "freed": freed,
        "deduped": deduped,
        "attack_diffs": attack_diffs,
        "unported": unported,
    }


def build_report(data):
    L = ["# Port report", "",
         f"Ported the v2 roster onto {len(data['ported'])} imported cards: attacks, aura and"
         " semblances now come from `RWBY-Adventuresv2/characters/*.go`.",
         f"{len(data['hand_made'])} hand-written cards ({', '.join(sorted(data['hand_made']))}) keep their scripts.",
         ""]
    L += [f"## Removed wiki-only cards ({len(data['removed'])})",
          "Base stats were all zero and no v2 file exists; the YAML and img/ directories are gone.",
          ""]
    L += [f"- {cid}" for cid in data["removed"]] or ["- none"]
    L += ["", f"## Cards with TODO(script) semblances ({len(data['todos'])})",
          "The v2 Main does more than set constants; the YAML carries the closest constant version."]
    L += [f"- {cid}: {todo}" for cid, todo in data["todos"]] or ["- none"]
    L += ["", f"## Padded cards (fewer than 4 v2 attacks, generic Strike added) ({len(data['padded'])})"]
    L += [f"- {cid}" for cid in data["padded"]] or ["- none"]
    L += ["", f"## Cards without a free attack ({len(data['freed'])})",
          "Every v2 attack had Every >= 3; the weakest attack lost its cooldown so the card always has a move."]
    L += [f"- {cid}" for cid in data["freed"]] or ["- none"]
    L += ["", f"## Cards with deduplicated attack ids ({len(data['deduped'])})"]
    L += [f"- {cid}" for cid in data["deduped"]] or ["- none"]
    L += ["", "## Edition variants with a different v2 attack set",
          "The engine merges variant attacks by id and cannot replace the parent's set, so these"
          " variants inherit the parent's attacks."]
    for cid, diffs in data["attack_diffs"]:
        L.append(f"- {cid}: {', '.join(diffs)}")
    if not data["attack_diffs"]:
        L.append("- none")
    L += ["", f"## v2 characters without a ported card ({len(data['unported'])})",
          "Cards with a script are written by hand and own these names; the imported adam-taurus"
          " was dropped for the hand-made adam."]
    L += [f"- {name}" for name in data["unported"]] or ["- none"]
    return "\n".join(L) + "\n"


def main(argv=None):
    parser = argparse.ArgumentParser(description="Port v2 attacks and semblances onto v3 YAML cards")
    parser.add_argument("--cards", required=True, help="cards repo directory containing yml/")
    parser.add_argument("--v2", default=str(Path.home() / "workspace/RWBY-Adventuresv2"),
                        help="RWBY-Adventuresv2 checkout")
    args = parser.parse_args(argv)

    cards_dir = Path(args.cards)
    v2dir = Path(os.path.expanduser(args.v2))
    data = port_all(cards_dir, v2dir)
    report = build_report(data)
    (cards_dir / "PORT_REPORT.md").write_text(report)
    print(report)


if __name__ == "__main__":
    sys.exit(main())

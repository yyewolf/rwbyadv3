#!/usr/bin/env python3
"""Import every RWBY character into the v3 card game.

Sources:
  - RWBY-Adventuresv2/characters/*.go  (stats, categories, edition variants, icons via LFS store)
  - rwby.fandom.com MediaWiki API      (characters missing from v2, battle artwork)

Outputs into the cards repo (submodule): cards/yml/<id>.yaml and cards/img/<id>/.
Existing hand-made cards (matched by card name) are never touched.

Requires: Python 3.9+, Pillow (images only). Network access for the wiki.
"""

import io
import json
import os
import re
import sys
import tempfile
import urllib.parse
import urllib.request
from pathlib import Path

try:
    from PIL import Image
except ImportError:
    Image = None

REPO = Path(__file__).resolve().parent.parent
CARDS = REPO / "cards"
V2 = Path(os.environ.get("V2_REPO", Path.home() / "workspace/RWBY-Adventuresv2"))
CACHE = Path(tempfile.gettempdir()) / "rwbyadv3-import-cache"
UA = {
    "User-Agent": "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36 rwbyadv3-import/1.0",
    "Accept": "image/avif,image/webp,image/apng,image/*,*/*;q=0.8, application/json;q=0.9, */*;q=0.7",
    "Accept-Language": "en-US,en;q=0.9",
    "Referer": "https://rwby.fandom.com/",
}
API = "https://rwby.fandom.com/api.php"

# filename suffix -> (cdn image prefix, display label, id slug)
EDITIONS = [
    ("SummerV2", "SummerV2", "Summer V2", "summer-v2"),
    ("Summer", "Summer", "Summer", "summer"),
    ("HalloweenV2", "HalloweenV2", "Halloween V2", "halloween-v2"),
    ("Halloween", "Halloween", "Halloween", "halloween"),
    ("ValentinesDay", "Valentines_Day", "Valentine's Day", "valentines-day"),
    ("ChineseNewYear", "Chinese_New_Year", "Chinese New Year", "cny"),
    ("CNY", "Chinese_New_Year", "Chinese New Year", "cny"),
    ("Xmas", "Xmas", "Christmas", "xmas"),
    ("Easter", "Easter", "Easter", "easter"),
    ("Birthday", "Birthday", "Birthday", "birthday"),
]
# hand-made cards that already exist in cards/yml
SKIP_NAMES = {"ruby rose", "nora valkyrie"}


def api(params):
    params["format"] = "json"
    req = urllib.request.Request(API + "?" + urllib.parse.urlencode(params), headers=UA)
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.load(r)


def http_get(url):
    req = urllib.request.Request(url, headers=UA)
    with urllib.request.urlopen(req, timeout=30) as r:
        return r.read()


# ---------------------------------------------------------------- v2 parsing

def parse_v2_characters():
    """Parse characters/*.go into {stem: char dict} and editions {parent_stem: [editions]}."""
    chars, editions = {}, {}
    for path in sorted((V2 / "characters").glob("*.go")):
        if path.name == "Loader.go":
            continue
        stem = path.stem
        text = path.read_text()
        if "CharacterStruct{" not in text:
            continue

        def stri(field):
            m = re.search(r'\b%s:\s*"((?:[^"\\]|\\.)*)"' % field, text)
            return m.group(1).replace('\\"', '"') if m else ""

        def integer(field):
            m = re.search(r"\b%s:\s*(-?\d+)" % field, text)
            return int(m.group(1)) if m else 0

        char = {
            "stem": stem,
            "name": stri("Name"),
            "category": stri("Category"),
            "rarity": integer("Rarity"),
            "limited": bool(re.search(r"\bLimited:\s*true", text)),
            "not_lootable": bool(re.search(r"\bNotLootable:\s*true", text)),
            "health": integer("Health"),
            "armor": integer("Armor"),
            "damage": integer("Damage"),
            "healing": integer("Healing"),
            "speed": integer("DodgeChance"),  # v3 speed == v2 DodgeChance
        }
        base_stem, edition = stem, None
        for suffix, _cdn, _label, _slug in EDITIONS:
            if stem.endswith(suffix) and stem[: -len(suffix)]:
                base_stem, edition = stem[: -len(suffix)], suffix
                break
        char["edition"] = edition
        if edition is None:
            chars[stem] = char
        else:
            editions.setdefault(base_stem, []).append(char)

    # typo-tolerant parent resolution (e.g. janinaWolSummer -> JaninaWolf)
    resolved = {}
    for base_stem, eds in editions.items():
        if base_stem in chars:
            resolved[base_stem] = eds
            continue
        candidates = [s for s in chars if s.startswith(base_stem) and len(s) - len(base_stem) <= 3]
        if len(candidates) == 1:
            print(f"  note: attached editions of '{base_stem}' to base '{candidates[0]}'")
            resolved[candidates[0]] = eds
        else:
            print(f"  WARNING: no base for editions of '{base_stem}', promoting first edition")
            first = sorted(eds, key=lambda e: len(e["edition"]))[0]
            first["edition"] = None
            chars[base_stem] = first
            rest = [e for e in eds if e is not first]
            if rest:
                resolved[base_stem] = rest
    return chars, resolved


def camel_to_snake(s):
    s = re.sub(r"(?<=[a-z0-9])(?=[A-Z])", "_", s)
    return s


def lfs_materialize(pointer_path):
    """Read a git-lfs pointer file and return the object bytes from the local store."""
    try:
        raw = pointer_path.read_bytes()
    except OSError:
        return None
    if not raw.startswith(b"version https://git-lfs"):
        return raw  # already materialized
    m = re.search(rb"oid sha256:([0-9a-f]{64})", raw)
    if not m:
        return None
    oid = m.group(1).decode()
    store = V2 / ".git/lfs/objects"
    for obj in (store / oid[:2] / oid[2:4] / oid[4:], store / oid[:2] / oid[2:]):
        try:
            return obj.read_bytes()
        except OSError:
            continue
    return None


def v2_cdn_dir(base_stem):
    root = V2 / "cdn/data"
    snake = camel_to_snake(base_stem)
    direct = root / snake
    if direct.is_dir():
        return direct
    for entry in root.iterdir():
        if entry.is_dir() and entry.name.lower().replace("_", "") == snake.lower().replace("_", ""):
            return entry
    return None


# ---------------------------------------------------------------- wiki side

def top_level_fields(body):
    fields, key, buf, depth = {}, None, [], 0
    i = 0
    while i < len(body):
        two = body[i : i + 2]
        if two == "{{":
            depth += 1
            buf.append(two)
            i += 2
            continue
        if two == "}}" and depth > 0:
            depth -= 1
            buf.append(two)
            i += 2
            continue
        if depth == 0 and body[i] == "|":
            if key:
                fields[key] = "".join(buf).strip()
            m = re.match(r"\|([A-Za-z ]+?)=", body[i:])
            if m:
                key, buf, i = m.group(1).strip(), [], i + m.end()
            else:
                key, buf, i = None, [], i + 1
            continue
        buf.append(body[i])
        i += 1
    if key:
        fields[key] = "".join(buf).strip()
    return fields


def parse_infobox(text):
    m = re.search(r"\{\{CharacterInfobox\b", text)
    if not m:
        return None
    depth, i = 1, m.end()
    while i < len(text) and depth:
        if text[i : i + 2] == "{{":
            depth += 1
            i += 2
        elif text[i : i + 2] == "}}":
            depth -= 1
            i += 2
        else:
            i += 1
    return top_level_fields(text[m.end() : i - 2])


def fetch_content(batch, prefix=""):
    d = api({"action": "query", "prop": "revisions", "rvprop": "content", "rvslots": "main",
             "titles": "|".join(prefix + t for t in batch), "formatversion": "2"})
    out = {}
    for p in d["query"]["pages"]:
        if p.get("missing"):
            continue
        rev = p.get("revisions") or [{}]
        out[p["title"].removeprefix(prefix)] = rev[0].get("slots", {}).get("main", {}).get("content", "")
    return out


def clean_wiki(s):
    s = re.sub(r"\{\{C\|([^}]*)\}\}", r" (\1)", s)
    s = re.sub(r"\[\[(?:[^|\]]*\|)?([^\]]+)\]\]", r"\1", s)
    s = re.sub(r"<ref[^>]*>.*?</ref>", "", s, flags=re.S)
    s = re.sub(r"<[^>]+>", "", s)
    return re.sub(r"\s+", " ", s).strip("* \n")


def bullet_list(s, limit=4):
    if not s:
        return []
    return [c for c in (clean_wiki(p) for p in re.split(r"\n?\*", s)) if c][:limit]


def scrape_wiki():
    """Return {page_title: {name, team, categories, image_file}} for non-DC characters."""
    cache = CACHE / "wiki.json"
    if cache.exists():
        return json.loads(cache.read_text())
    members = api({"action": "query", "list": "categorymembers", "cmtitle": "Category:Characters", "cmlimit": "max"})
    titles = [m["title"] for m in members["query"]["categorymembers"] if not m["title"].startswith("Minor Characters")]

    infoboxes, still = {}, list(titles)
    for i in range(0, len(titles), 50):
        for name, content in fetch_content(titles[i : i + 50], "Template:").items():
            f = parse_infobox(content)
            if f:
                infoboxes[name] = f
                still.remove(name)
    for i in range(0, len(still), 50):
        for name, content in fetch_content(still[i : i + 50]).items():
            f = parse_infobox(content)
            if f:
                infoboxes[name] = f

    dc_cats = {"DC Characters", "Justice League"}
    excluded = set()
    for i in range(0, len(titles), 50):
        d = api({"action": "query", "prop": "categories", "cllimit": "max",
                 "titles": "|".join(titles[i : i + 50]), "formatversion": "2"})
        for p in d["query"]["pages"]:
            cats = {c["title"].removeprefix("Category:") for c in p.get("categories", [])}
            if cats & dc_cats:
                excluded.add(p["title"])

    def first_image(value):
        if not value:
            return None
        if "<gallery>" in value:
            inner = value.split("<gallery>", 1)[1].split("</gallery>", 1)[0]
            for line in inner.strip().splitlines():
                name = line.split("|")[0].strip()
                if name:
                    return name
            return None
        return value.strip().splitlines()[0].strip() or None

    result = {}
    for title, f in infoboxes.items():
        if title in excluded:
            continue
        team_raw = clean_wiki(f.get("Team", "")).strip("[")
        team = ""
        m = re.match(r"^Team ([A-Za-z ]+)$", team_raw)
        if m:
            team = m.group(1).strip()
        result[title] = {
            "name": f.get("Name") or title,
            "team": team,
            "categories": bullet_list(f.get("Affiliation", "")),
            "image_file": first_image(f.get("Image", "")),
        }
    CACHE.mkdir(parents=True, exist_ok=True)
    cache.write_text(json.dumps(result, ensure_ascii=False, indent=1))
    print(f"  wiki: {len(result)} characters scraped ({len(excluded)} DC/crossover excluded)")
    return result


def fetch_wiki_art(image_file):
    """Download one wiki image (460px thumb) via the imageinfo API, return bytes or None. Cached."""
    if not image_file:
        return None
    dest = CACHE / "art" / re.sub(r"[^\w.-]", "_", image_file)
    if dest.exists():
        return dest.read_bytes()
    try:
        d = api({"action": "query", "titles": "File:" + image_file, "prop": "imageinfo",
                 "iiprop": "url", "iiurlwidth": "460", "formatversion": "2"})
        ii = d["query"]["pages"][0].get("imageinfo", [{}])[0]
        url = ii.get("thumburl") or ii.get("url")
        if not url:
            return None
        data = http_get(url)
    except Exception:
        return None
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_bytes(data)
    return data


# ---------------------------------------------------------------- images

def fit_contain(img, box_w, box_h, max_upscale=None):
    img = img.convert("RGBA")
    w, h = img.size
    scale = min(box_w / w, box_h / h, 1.0 if max_upscale is None else max_upscale)
    if scale != 1.0:
        img = img.resize((max(1, round(w * scale)), max(1, round(h * scale))), Image.LANCZOS)
    canvas = Image.new("RGBA", (box_w, box_h), (0, 0, 0, 0))
    canvas.paste(img, ((box_w - img.width) // 2, (box_h - img.height) // 2), img)
    return canvas


def placeholder(color=(42, 42, 53)):
    if Image is None:
        return None
    return Image.new("RGBA", (460, 400), color + (255,))


def write_image(dest, img):
    dest.parent.mkdir(parents=True, exist_ok=True)
    img.save(dest)


# ---------------------------------------------------------------- card writing

def yaml_scalar(s):
    if s == "":
        return '""'
    if re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 \-\(\)',\.\&!?/]*", s) and ": " not in s and " #" not in s:
        return s
    return json.dumps(s, ensure_ascii=False)


def slug(name):
    s = re.sub(r"[^a-z0-9]+", "-", name.lower()).strip("-")
    return s or "card"


def write_card(path, card):
    lines = [
        f"id: {card['id']}",
        f"name: {yaml_scalar(card['name'])}",
        "type: character",
        f"team: {yaml_scalar(card['team'])}",
        "categories: [" + ", ".join(yaml_scalar(c) for c in card["categories"]) + "]",
        "base_stats:",
        f"  health: {card['health']}",
        f"  armor: {card['armor']}",
        f"  damage: {card['damage']}",
        f"  healing: {card['healing']}",
        f"  speed: {card['speed']}",
    ]
    if card["variants"]:
        lines.append("variants:")
        for v in card["variants"]:
            lines.append(f"- id: {v['id']}")
            lines.append(f"  name: {yaml_scalar(v['name'])}")
            lines.append("  categories: [" + ", ".join(yaml_scalar(c) for c in v["categories"]) + "]")
            if v["has_stats"]:
                lines += [
                    f"  base_stats:",
                    f"    health: {v['health']}",
                    f"    armor: {v['armor']}",
                    f"    damage: {v['damage']}",
                    f"    healing: {v['healing']}",
                    f"    speed: {v['speed']}",
                ]
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("\n".join(lines) + "\n")


# ---------------------------------------------------------------- main

def main():
    print("== parsing v2 characters ==")
    bases, editions = parse_v2_characters()
    n_eds = sum(len(v) for v in editions.values())
    print(f"  v2: {len(bases)} base characters, {n_eds} edition variants")

    print("== scraping wiki ==")
    wiki = scrape_wiki()
    wiki_by_name = {}
    for title, w in wiki.items():
        wiki_by_name.setdefault(w["name"].lower(), w)
        wiki_by_name.setdefault(title.lower(), w)

    # hand-made cards: files present but not written by a previous import run
    manifest_path = CARDS / ".imported.json"
    manifest = json.loads(manifest_path.read_text()) if manifest_path.exists() else {}
    hand_made_names, hand_made_ids = set(SKIP_NAMES), set()
    for p in (CARDS / "yml").glob("*.yaml"):
        text = p.read_text()
        m = re.search(r"^id:\s*(.+)$", text, re.M)
        n = re.search(r"^name:\s*(.+)$", text, re.M)
        if not (m and n):
            continue
        card_id, name = m.group(1).strip().strip('"'), n.group(1).strip().strip('"')
        if card_id not in manifest:
            hand_made_ids.add(card_id)
            hand_made_names.add(name.lower())

    taken_ids = set(hand_made_ids)
    skipped, no_art, generated = [], [], []

    v2_names = {c["name"].lower() for c in bases.values()}
    v2_slugs = {slug(c["name"]) for c in bases.values()}

    def stats_of(c):
        return (c["health"], c["armor"], c["damage"], c["healing"], c["speed"])

    def write_images(card_id, icon_bytes, art_bytes, editions_for_images, stem):
        """battle.png prefers wiki art, falls back to the icon; icons come from v2 else art."""
        img_dir = CARDS / "img" / card_id
        icon_img = art_img = None
        if icon_bytes:
            img_dir.mkdir(parents=True, exist_ok=True)
            (img_dir / "icon.webp").write_bytes(icon_bytes)
            try:
                icon_img = Image.open(io.BytesIO(icon_bytes))
            except Exception:
                icon_img = None
        if art_bytes and Image is not None:
            try:
                art_img = Image.open(io.BytesIO(art_bytes))
            except Exception:
                art_img = None
        if icon_img is None and art_img is not None:
            write_image(img_dir / "icon.webp", fit_contain(art_img, 128, 128))
        if art_img is not None:
            write_image(img_dir / "battle.png", fit_contain(art_img, 460, 400))
        elif icon_img is not None:
            write_image(img_dir / "battle.png", fit_contain(icon_img, 460, 400, max_upscale=3))
        else:
            ph = placeholder()
            write_image(img_dir / "battle.png", ph)
            write_image(img_dir / "icon.webp", ph.resize((128, 128)))
            return False
        # edition icons when available, else variants inherit the parent's images
        cdn = v2_cdn_dir(stem) if stem else None
        for _suffix, cdn_prefix, _label, eslug in editions_for_images:
            ed_icon = lfs_materialize(cdn / f"{cdn_prefix}_Icon.webp") if cdn else None
            if not ed_icon or Image is None:
                continue
            try:
                ed_img = Image.open(io.BytesIO(ed_icon))
            except Exception:
                continue
            vdir = img_dir / eslug
            write_image(vdir / "icon.webp", ed_img)
            write_image(vdir / "battle.png", fit_contain(ed_img, 460, 400, max_upscale=3))
        return True

    for stem, base in sorted(bases.items()):
        if base["name"].lower() in hand_made_names:
            skipped.append(f"{base['name']} (hand-made card exists)")
            continue
        card_id = slug(base["name"])
        if card_id in taken_ids:
            print(f"  WARNING: duplicate id '{card_id}' for {base['name']}, skipped")
            continue
        taken_ids.add(card_id)

        category = re.sub(r"\s*\((?:Limited[^)]*)\)\s*$", "", base["category"]).strip() or base["category"]
        m = re.match(r"^Team ([A-Za-z]+)$", category)
        team = m.group(1) if m else ""
        categories = [category] if category else []

        variants = []
        for ed in sorted(editions.get(stem, []), key=lambda e: e["edition"]):
            if ed["name"].lower() in hand_made_names:
                continue
            _suffix, _cdn, label, eslug = next(x for x in EDITIONS if x[0] == ed["edition"])
            variants.append({
                "id": f"{card_id}/{eslug}",
                "name": f"{base['name']} {label} Edition",
                "categories": categories + [label],
                "has_stats": stats_of(ed) != stats_of(base),
                "health": ed["health"], "armor": ed["armor"], "damage": ed["damage"],
                "healing": ed["healing"], "speed": ed["speed"],
            })

        write_card(CARDS / "yml" / f"{card_id}.yaml", {
            "id": card_id, "name": base["name"], "team": team, "categories": categories,
            "health": base["health"], "armor": base["armor"], "damage": base["damage"],
            "healing": base["healing"], "speed": base["speed"], "variants": variants,
        })
        generated.append(card_id)

        cdn = v2_cdn_dir(stem)
        icon_bytes = lfs_materialize(cdn / "Default_Icon.webp") if cdn else None
        art_bytes = fetch_wiki_art(wiki_by_name.get(base["name"].lower(), {}).get("image_file"))
        eds_for_images = [(s, c, l, sl) for s, c, l, sl in EDITIONS
                          if any(e["edition"] == s for e in editions.get(stem, []))]
        if not write_images(card_id, icon_bytes, art_bytes, eds_for_images, stem):
            no_art.append(base["name"])

    # --- wiki-only characters
    for title, w in sorted(wiki.items()):
        if w["name"].lower() in hand_made_names or w["name"].lower() in v2_names:
            continue
        if slug(w["name"]) in v2_slugs:
            continue
        card_id = slug(w["name"])
        if card_id in taken_ids:
            continue
        taken_ids.add(card_id)
        write_card(CARDS / "yml" / f"{card_id}.yaml", {
            "id": card_id, "name": w["name"], "team": w["team"], "categories": w["categories"] or [],
            "health": 0, "armor": 0, "damage": 0, "healing": 0, "speed": 0, "variants": [],
        })
        generated.append(card_id)
        image_file = w["image_file"]
        if image_file and "blankcharacter" in image_file.lower():
            image_file = None
        art_bytes = fetch_wiki_art(image_file)
        if not write_images(card_id, None, art_bytes, [], None):
            no_art.append(w["name"])

    manifest.update({cid: cid for cid in generated})
    manifest_path.write_text(json.dumps(manifest, indent=1, sort_keys=True))

    print(f"\n== done ==")
    print(f"generated/refreshed: {len(generated)} cards -> cards/yml/")
    print(f"skipped (hand-made): {len(skipped)}")
    for s in skipped:
        print(f"  - {s}")
    print(f"no artwork found (placeholder used): {len(no_art)}")
    for s in no_art:
        print(f"  - {s}")


if __name__ == "__main__":
    main()

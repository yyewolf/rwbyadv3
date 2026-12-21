"""Gives the card art one look.

  tools/art/.venv/bin/python tools/art/normalize.py [--icons] [card ids...]

Reads each card's source picture, cards/art/<id>.png, and writes its
transparent, uniformly framed portrait as cards/img/<id>/battle.png (512px),
icon.webp (128px) and icon@2x.webp (256px). Without ids it does every card.
--icons rewrites just the two thumbnails from the shipped battle.png, without
re-running the models. The backdrop, tier color and rim light are drawn
where the art is shown (GameCard cutout on the web, cards.Portrait in
Discord), so one cutout serves every rarity.

Steps per card:
1. Cut the subject out. 79 sources are a scene inside a 280px window padded
   to 460px; those are segmented with two rembg models and the cleaner mask
   wins. The others are already cutouts and keep their alpha.
2. Frame it. Characters with a detectable face get a bust crop with the face
   at a fixed size and height. Everything else (Grimm, action poses, pets)
   fits whole into the square, standing on its bottom edge.
   Crops that cut through a body fade out at the bottom.
3. Even out the grade: alpha weighted levels and saturation pulled halfway
   toward a shared target, so screenshots and fan art sit closer together.
"""
import glob
import hashlib
import json
import os
import sys

import cv2
import numpy as np
from PIL import Image, ImageOps

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
IMG = os.path.join(ROOT, 'cards', 'img')
ART = os.path.join(ROOT, 'cards', 'art')
YML = os.path.join(ROOT, 'cards', 'yml')
# Cutouts and the model downloads are cached outside git.
OUT = os.environ.get('ART_CACHE', os.path.expanduser('~/.cache/rwbyadv3-art'))
CASCADE = os.path.join(OUT, 'lbpcascade_animeface.xml')
ICON = 128
# Hidpi screens pull icon@2x.webp instead (GameCard's srcset).
ICON2X = 256
CASCADE_URL = 'https://raw.githubusercontent.com/nagadomi/lbpcascade_animeface/master/lbpcascade_animeface.xml'

SIZE = 512
# Bust framing: the square is at least FACE_SPAN detected faces wide.
FACE_SPAN = 2.6
# Air above the head, as a share of the square.
HEADROOM = 0.05
# Sources are already framed portraits, and the owner found tighter crops
# lost arms, shoulders and bodies: the square spans at least this share of
# the figure's width and of its height.
MIN_WIDTH = 0.9
MIN_HEIGHT = 0.8
# Event edition art (variants) is full figures: the square spans this share of the
# figure's height, enough to show the costume.
OUTFIT_HEIGHT = 0.9
# Faceless characters: the square spans this share of the figure's short side.
UPPER_SHARE = 0.8
# Whole-subject framing: margin around the subject, as a share of the square.
FIT_MARGIN = 0.08
# Whole-subject framing: the square spans at least this share of its width.
GRIMM_WIDTH = 0.65
# Busts fade out over the bottom FADE share of the square, so a body cut off
# by its source frame dissolves instead of ending on a hard line.
FADE = 0.22
# Grade targets: mean saturation (HSV, 0-255) and how far to pull toward it.
SAT_TARGET = 120
SAT_PULL = 0.5
LEVELS_PULL = 0.6

MODELS = ('isnet-general-use', 'isnet-anime')
# Hand fixes for cards the detector gets wrong, keyed by card id:
# "face": [x, y, w, h] in battle.png pixels frames the card as a bust around
# that face; "framing": "whole" shows the whole subject (pets, chibi art).
# Box the face itself (brow to chin), not the hair or hood. "model": a rembg
# model for scenes both default models leave scenery in (birefnet-general-lite
# is the strongest that fits in memory, 8 s a card), or a list of models whose
# masks are merged when each drops a different part. "keep_box": [x0, y0,
# x1, y1] in source pixels drops everything outside (bystanders); "keep_poly":
# [[x, y], ...] does the same along a polygon, for a bystander behind an arm. "zoom":
# scales the final crop, above 1 brings the subject closer. "nudge": moves the
# crop up by that share of its side, so a head or horn clears the top.
# "outfit": false frames a variant like a base card (its art is a portrait,
# not a full figure).
OVERRIDES = os.path.join(HERE, 'overrides.json')


def card_ids():
    paths = glob.glob(os.path.join(ART, '*.png')) + glob.glob(os.path.join(ART, '*', '*.png'))
    return sorted(os.path.relpath(p, ART)[:-len('.png')] for p in paths)


def card_type(card_id):
    """character or grimm, read from the base card's yaml (variants share it)."""
    base = card_id.split('/')[0]
    with open(os.path.join(YML, base + '.yaml')) as f:
        for line in f:
            if line.startswith('type:'):
                return line.split(':', 1)[1].strip()
    return 'character'


def is_windowed(alpha):
    """True for the v1 layout: an opaque scene in a centered window, empty side columns."""
    cols = (alpha > 16).mean(axis=0)
    opaque = np.flatnonzero(cols > 0.98)
    return (alpha < 16).mean() > 0.2 and len(opaque) > 0 and \
        (cols[: opaque[0]] < 0.02).all() and (cols[opaque[-1] + 1:] < 0.02).all()


def mask_mess(alpha):
    """Share of the subject that is half transparent: ghosts and leftover scene score high."""
    partial = ((alpha > 24) & (alpha < 230)).sum()
    solid = (alpha >= 230).sum()
    return partial / max(solid, 1)


def keep_subject(rgba, solid_at=200):
    """Drop what the model kept that is not the subject: specks apart from
    it, and half transparent veils (light streaks, glows) around it. Only
    soft alpha hugging a big solid region survives."""
    arr = np.array(rgba)
    solid = (arr[..., 3] > solid_at).astype(np.uint8)
    n, labels, stats, _ = cv2.connectedComponentsWithStats(solid, connectivity=8)
    if n < 2:
        return rgba
    areas = stats[1:, cv2.CC_STAT_AREA]
    # Keep every region at least a tenth of the biggest: a weapon or a
    # detached hand is part of the card, a speck of sky is not.
    keep = np.isin(labels, 1 + np.flatnonzero(areas >= 0.1 * areas.max()))
    near = cv2.dilate(keep.astype(np.uint8), np.ones((9, 9), np.uint8)) > 0
    # A faint veil over the scene (alpha under ~15%) is never the subject.
    arr[..., 3] = np.where(near & (arr[..., 3] > 40), arr[..., 3], 0)
    return Image.fromarray(arr)


def session(name):
    import onnxruntime as ort
    from rembg import new_session

    # Without the arena, BiRefNet peaks near 7 GB instead of 12.
    opts = ort.SessionOptions()
    opts.enable_cpu_mem_arena = False
    opts.enable_mem_pattern = False
    return new_session(name, sess_opts=opts)


def cut_out(rgba, sessions, models=MODELS, union=False):
    from rembg import remove

    alpha = np.array(rgba)[..., 3]
    if (alpha > 250).all():
        # A full scene with no window: segment all of it.
        xs = np.array([0, rgba.width - 1])
    elif is_windowed(alpha):
        xs = np.flatnonzero((alpha > 16).mean(axis=0) > 0.98)
    else:
        return rgba, 'source alpha'
    window = rgba.crop((int(xs[0]), 0, int(xs[-1]) + 1, rgba.height)).convert('RGB')
    def run(name):
        if name not in sessions:
            sessions[name] = session(name)
        return remove(window, session=sessions[name])

    if union:
        # Each model drops a different part of the figure (clothes the color
        # of the sky, skin the color of a wall): keep what any of them kept.
        cuts = [np.array(run(m)) for m in models]
        merged = cuts[0].copy()
        merged[..., 3] = np.max([c[..., 3] for c in cuts], axis=0)
        out = Image.new('RGBA', rgba.size)
        # Merged masks are softer where only one model was sure (an arm
        # against a wall of its own color): count those as solid too.
        out.paste(keep_subject(Image.fromarray(merged), solid_at=128), (int(xs[0]), 0))
        return out, '+'.join(models)
    best = None
    for name in models:
        cut = run(name)
        score = mask_mess(np.array(cut)[..., 3])
        if best is None or score < best[0]:
            best = (score, name, cut)
    out = Image.new('RGBA', rgba.size)
    out.paste(keep_subject(best[2]), (int(xs[0]), 0))
    return out, best[1]


def find_face(rgba, cascade):
    rgb = np.array(rgba.convert('RGB'))
    gray = cv2.equalizeHist(cv2.cvtColor(rgb, cv2.COLOR_RGB2GRAY))
    faces = cascade.detectMultiScale(gray, 1.05, 3, minSize=(32, 32))
    if len(faces) == 0:
        return None
    # The biggest face is the card's character; small hits are noise or crowd.
    x, y, w, h = max(faces, key=lambda f: f[2] * f[3])
    return int(x), int(y), int(w), int(h)


def plausible(face, rgba):
    """A face the cutout agrees with: on the subject, in the top half of
    the figure, and not hugging its side. The cascade fires on clothing,
    hands and scenery; a false face frames an empty corner."""
    alpha = np.array(rgba)[..., 3] > 32
    ys, xs = np.nonzero(alpha)
    x0, x1, y0, y1 = xs.min(), xs.max() + 1, ys.min(), ys.max() + 1
    x, y, w, h = face
    cx, cy = x + w / 2, y + h / 2
    on_subject = alpha[y: y + h, x: x + w].mean() > 0.6
    upper = cy < y0 + 0.5 * (y1 - y0)
    inside = x0 + 0.1 * (x1 - x0) < cx < x1 - 0.1 * (x1 - x0)
    return on_subject and upper and inside


def frame(rgba, face, kind, whole=False, portrait=True):
    """The crop box (may run past the source: the cutout is transparent there)."""
    alpha = np.array(rgba)[..., 3].copy()
    # Frame the figure, not stray specks: one lone pixel far from it (left in
    # ruby/summer's source) widened the box and pushed the figure off center.
    n, labels, stats, _ = cv2.connectedComponentsWithStats((alpha > 32).astype(np.uint8), connectivity=8)
    if n > 2:
        areas = stats[1:, cv2.CC_STAT_AREA]
        specks = np.isin(labels, 1 + np.flatnonzero(areas < 0.01 * areas.max()))
        alpha[specks] = 0
    ys, xs = np.nonzero(alpha > 32)
    x0, x1, y0, y1 = xs.min(), xs.max() + 1, ys.min(), ys.max() + 1
    # Portrait floors only hold for the windowed screenshots; a source that
    # was already a cutout is often a full figure, framed by its face.
    min_w, min_h = {True: (MIN_WIDTH, MIN_HEIGHT), 'outfit': (MIN_WIDTH, OUTFIT_HEIGHT)}.get(portrait, (0, 0))
    if face is not None:
        x, y, w, h = face
        # Sources are already portraits: never crop tighter than the figure's
        # width, or arms and shoulders fall off the card.
        side = max(FACE_SPAN * max(w, h), min_w * (x1 - x0), min_h * (y1 - y0))
        cx = x + w / 2
        # The cascade boxes the face, not the hair, ears or horns above it:
        # the head's real top sets the air above it.
        # Bunny ears, hats and buns stick out past the face's own columns.
        above = alpha[:, max(int(x - w / 2), 0): int(x + 1.5 * w)] > 32
        head_top = int(np.argmax(above.any(axis=1)))
        # Tall bunny ears can lean out of that band: a figure top within a
        # few faces above the face is still the head.
        if y0 < head_top and y0 >= y - 2.5 * h:
            head_top = int(y0)
        framing = 'bust'
    elif kind == 'character' and not whole:
        # No face found (action poses, masks, profiles): assume the head is
        # at the top of the figure and take its upper part, centered on the
        # top band of the silhouette rather than on weapons flung sideways.
        side = max(min(x1 - x0, y1 - y0) * UPPER_SHARE, 0.45 * (y1 - y0), min_h * (y1 - y0),
                   min_w * (x1 - x0))
        band = alpha[y0: y0 + max(int(0.3 * side), 1)] > 32
        cols = np.flatnonzero(band.any(axis=0))
        cx = (cols.min() + cols.max() + 1) / 2
        head_top = y0
        framing = 'upper'
    else:
        framing = None
    if framing:
        cap = (1 + HEADROOM) * (y1 - y0)
        side = min(side, cap)
        # Widen until the shoulders and arms on screen fit: a bust that cuts
        # an arm at the card's side looks like a mistake (sage-ayana). Weapons
        # flung far out may still run off; the growth is bounded.
        for _ in range(2):
            top = head_top - HEADROOM * side
            rows = alpha[max(int(top), 0): max(int(top + (1 - FADE) * side), 1)] > 32
            cols = np.flatnonzero(rows.any(axis=0))
            if len(cols) == 0:
                break
            span = cols.max() + 1 - cols.min()
            if span <= 0.96 * side:
                break
            side = min(span / 0.96, 1.4 * side, cap)
            cx = (cols.min() + cols.max() + 1) / 2
        top = head_top - HEADROOM * side
        # Never frame below the subject's lowest pixel: an empty band under a
        # body cut off by the source window reads as a floating torso.
        if top + side > y1:
            top = y1 - side
        return (cx - side / 2, top, cx + side / 2, top + side), framing
    # Creatures fill the card: height fits with a margin, while a long body
    # or wingspan may run off the sides rather than shrink the whole beast.
    side = max(GRIMM_WIDTH * (x1 - x0), (y1 - y0) / (1 - 2 * FIT_MARGIN))
    left = (x0 + x1) / 2 - side / 2
    top = y1 + FIT_MARGIN * side - side
    return (left, top, left + side, top + side), 'whole'


def crop(rgba, box):
    left, top, right, bottom = (int(round(v)) for v in box)
    canvas = Image.new('RGBA', (right - left, bottom - top))
    canvas.paste(rgba, (-left, -top))
    return canvas.resize((SIZE, SIZE), Image.LANCZOS)


def fade_bottom(rgba):
    arr = np.array(rgba)
    ramp = np.clip((np.arange(SIZE) - (1 - FADE) * SIZE) / (FADE * SIZE), 0, 1)
    keep = 1 - ramp * ramp * (3 - 2 * ramp)  # smoothstep
    arr[..., 3] = (arr[..., 3] * keep[:, None]).astype(np.uint8)
    return Image.fromarray(arr)


def defringe(rgba):
    """Drop the old scene from the cutout's edge.

    Edge pixels mix the subject with whatever stood behind it, which shows as
    a pale or green halo on the new backdrop. Repaint the soft pixels with
    the color of the solid subject next to them. The mask itself is left
    alone: shaving it broke hairpins and fine strands (higanbana-waitress).
    """
    arr = np.array(rgba).astype(np.float32)
    alpha = arr[..., 3]
    solid = (alpha >= 200).astype(np.float32)
    rgb = arr[..., :3]
    # Normalized convolution: the mean solid color around each pixel.
    num = cv2.GaussianBlur(rgb * solid[..., None], (0, 0), 3)
    den = cv2.GaussianBlur(solid, (0, 0), 3)[..., None]
    fill = np.where(den > 1e-3, num / np.maximum(den, 1e-3), rgb)
    rgb = np.where(solid[..., None] > 0, rgb, fill)
    return Image.fromarray(np.dstack([rgb, alpha]).clip(0, 255).astype(np.uint8))


def grade(rgba):
    arr = np.array(rgba).astype(np.float32)
    a = arr[..., 3] / 255
    weight = a > 0.5
    if weight.sum() < 100:
        return rgba
    rgb = arr[..., :3]
    lum = rgb @ np.array([0.299, 0.587, 0.114], dtype=np.float32)
    lo, hi = np.percentile(lum[weight], [1, 99])
    if hi - lo > 20:
        stretched = (rgb - lo) * (255 / (hi - lo))
        rgb = rgb + LEVELS_PULL * (stretched - rgb)
    rgb = np.clip(rgb, 0, 255).astype(np.uint8)
    hsv = cv2.cvtColor(rgb, cv2.COLOR_RGB2HSV).astype(np.float32)
    mean_s = hsv[..., 1][weight].mean()
    if mean_s > 8:
        gain = 1 + SAT_PULL * (SAT_TARGET / mean_s - 1)
        hsv[..., 1] = np.clip(hsv[..., 1] * min(max(gain, 0.7), 1.5), 0, 255)
    rgb = cv2.cvtColor(hsv.astype(np.uint8), cv2.COLOR_HSV2RGB)
    return Image.fromarray(np.dstack([rgb, arr[..., 3].astype(np.uint8)]))


def write_icons(img, art):
    # The web thumbnail set: icon.webp for 1x screens and a 256px
    # icon@2x.webp, which hidpi screens pull through GameCard's srcset to
    # stay sharp at the small card sizes.
    art.resize((ICON, ICON), Image.LANCZOS).save(os.path.join(img, 'icon.webp'), quality=90, method=6)
    art.resize((ICON2X, ICON2X), Image.LANCZOS).save(os.path.join(img, 'icon@2x.webp'), quality=90, method=6)


def icons_only(ids):
    # Rewrite the thumbnails from the shipped battle.png, without re-running
    # the models: for after a change that only touched the thumbnail sizes.
    for card_id in ids or card_ids():
        img = os.path.join(IMG, card_id)
        battle = os.path.join(img, 'battle.png')
        if not os.path.exists(battle):
            print(f'{card_id:28} no battle.png, skipped', flush=True)
            continue
        write_icons(img, Image.open(battle))
        print(f'{card_id:28} icons', flush=True)


def main(ids):
    import urllib.request

    os.makedirs(OUT, exist_ok=True)
    if not os.path.exists(CASCADE):
        urllib.request.urlretrieve(CASCADE_URL, CASCADE)
    cascade = cv2.CascadeClassifier(CASCADE)
    # Filled on first use: a rerun on cached cutouts never loads the models.
    sessions = {}

    with open(OVERRIDES) as f:
        overrides = json.load(f)

    manifest_path = os.path.join(OUT, 'manifest.json')
    manifest = {}
    if os.path.exists(manifest_path):
        with open(manifest_path) as f:
            manifest = json.load(f)

    for card_id in ids or card_ids():
        fix = overrides.get(card_id, {})
        path = os.path.join(ART, card_id + '.png')
        with open(path, 'rb') as f:
            sha = hashlib.sha1(f.read()).hexdigest()
        src = Image.open(path)
        src = ImageOps.exif_transpose(src).convert('RGBA')
        dest = os.path.join(OUT, card_id)
        os.makedirs(dest, exist_ok=True)
        # Segmentation is the slow step: keep the cutout so framing and grade
        # can be tuned without running the models again. A new source
        # picture or a new model choice cuts it again.
        cached = os.path.join(dest, 'cutout.png')
        fresh = manifest.get(card_id, {})
        if os.path.exists(cached) and fresh.get('sha') == sha and fresh.get('model') == fix.get('model') \
                and fresh.get('keep_box') == fix.get('keep_box') and fresh.get('keep_poly') == fix.get('keep_poly'):
            cut, method = Image.open(cached).convert('RGBA'), manifest[card_id]['cutout']
        else:
            model = fix.get('model')
            if isinstance(model, list):
                cut, method = cut_out(src, sessions, model, union=True)
            else:
                cut, method = cut_out(src, sessions, [model] if model else MODELS)
            if 'keep_box' in fix or 'keep_poly' in fix:
                # Bystanders touching the subject: keep only this box, or
                # this polygon where the subject's outline is not straight.
                arr = np.array(cut)
                mask = np.zeros(arr.shape[:2], np.uint8)
                if 'keep_poly' in fix:
                    cv2.fillPoly(mask, [np.array(fix['keep_poly'], np.int32)], 1)
                else:
                    x0, y0, x1, y1 = fix['keep_box']
                    mask[y0:y1, x0:x1] = 1
                arr[..., 3] = np.where(mask > 0, arr[..., 3], 0)
                cut = Image.fromarray(arr)
            if method != 'source alpha':
                cut = defringe(cut)
            cut.save(cached)
        kind = card_type(card_id)
        face = fix.get('face')
        whole = fix.get('framing') == 'whole'
        if face is None and kind == 'character' and not whole:
            face = find_face(src, cascade)
            if face is not None and not plausible(face, cut):
                face = None
        # Event editions are full figures where the outfit is the point:
        # show the body down to about the waist, not just the face.
        outfit = '/' in card_id and fix.get('outfit', True)
        portrait = 'outfit' if outfit else method != 'source alpha'
        box, framing = frame(cut, face, kind, whole, portrait=portrait)
        if 'zoom' in fix:
            # Hand tuned scale for one card: >1 brings the subject closer.
            left, top, right, bottom = box
            cx, cy, half = (left + right) / 2, (top + bottom) / 2, (right - left) / 2 / fix['zoom']
            box = (cx - half, cy - half, cx + half, cy + half)
        if 'nudge' in fix:
            # Moves the crop up by this share of its side (content moves down).
            left, top, right, bottom = box
            dy = fix['nudge'] * (right - left)
            box = (left, top - dy, right, bottom - dy)
        art = grade(crop(cut, box))
        if framing != 'whole':
            art = fade_bottom(art)
        img = os.path.join(IMG, card_id)
        os.makedirs(img, exist_ok=True)
        art.save(os.path.join(img, 'battle.png'), optimize=True)
        write_icons(img, art)
        manifest[card_id] = {'type': kind, 'cutout': method, 'framing': framing, 'sha': sha,
                             'model': fix.get('model'), 'keep_box': fix.get('keep_box'),
                             'keep_poly': fix.get('keep_poly')}
        print(f'{card_id:28} {kind:9} {method:18} {framing}', flush=True)

    with open(manifest_path, 'w') as f:
        json.dump(dict(sorted(manifest.items())), f, indent=1)


if __name__ == '__main__':
    flags = [a for a in sys.argv[1:] if a.startswith('--')]
    unknown = [a for a in flags if a != '--icons']
    if unknown:
        sys.exit(f'unknown flags: {" ".join(unknown)}')
    ids = [a for a in sys.argv[1:] if not a.startswith('--')]
    if '--icons' in flags:
        icons_only(ids)
    else:
        main(ids)

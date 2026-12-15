"""Throwaway: rarity tiers of the brass stack. Usage: python3 -I tiers.py <out_dir>"""
import json, os, sys
sys.path.insert(0, os.path.dirname(__file__))
from stacks import *  # noqa: F401,F403

LEAD = 0.04          # silence before the first note in the win-jingle files
F_CHORD = 14 * WJ_STEP
BB_CHORD = 20 * WJ_STEP
BRASS = [('WinBrass', 0.55), ('WinStrings', 0.45), ('WinPizzicato', 0.6), ('WinGrandPiano', 0.5)]
LIGHT = [('WinPizzicato', 0.7), ('WinGrandPiano', 0.55)]


def tier(out, seed, parts, start, build=False, finale=False, pack_open=True):
    m = Mix(6.0, seed)
    rng = np.random.default_rng(seed + 100)
    t = 0.0
    if pack_open:
        m.add(find(KEN, 'cards-pack-open-1.ogg'), 0.0, 0.55)
        t = 0.33
    if build:
        m.add(timpani_swell(1.6), 0.15, 0.9)
        t = 1.75
    m.add(find(KEN, 'card-place-3.ogg'), t - 0.03, 0.7)
    cut = int((LEAD + start - 0.01) * SR) if start else 0
    fade = int(0.006 * SR)
    for name, g in parts:
        x = layer(name, rng)[cut:].copy()
        x[:fade] *= np.linspace(0, 1, fade)[:, None]
        m.add(x, t, g, pan=rng.uniform(-0.45, 0.45), human=0.01)
    final = t + (BB_CHORD - start)
    if finale:
        m.play(cello, 46, final, 0.8)
        for n in (58, 62, 65):
            m.play(horn, n, final, 0.5)
    sos = butter(2, 7500, 'low', fs=SR, output='sos')
    m.buf = sosfilt(sos, m.buf, axis=0).astype(np.float32)
    m.room(0.22, decay=1.1)
    m.write(out)


TIERS = [
    ('1-common', 'common: pizzicato + piano, the landing chord only', dict(parts=LIGHT, start=BB_CHORD), -21),
    ('2-rare', 'rare: brass stack, last two chords', dict(parts=BRASS, start=F_CHORD), -19),
    ('3-epic', 'epic: the full brass stack', dict(parts=BRASS, start=0), -17),
    ('4-legendary', 'legendary: timpani build-up → full brass stack + real horn and cello on the landing',
     dict(parts=BRASS, start=0, build=True, finale=True), -15.5),
    ('5-legendary-nobuild', 'legendary without the build-up: full brass stack + horn and cello',
     dict(parts=BRASS, start=0, finale=True), -15.5),
]

if __name__ == '__main__':
    out = sys.argv[1]
    os.makedirs(out, exist_ok=True)
    meta = []
    for cid, desc, kw, lufs in TIERS:
        tier(os.path.join(out, cid + '.wav'), 1, **kw)
        meta.append({'id': cid, 'desc': desc, 'lufs': lufs})
        print('ok', cid)
    json.dump(meta, open(os.path.join(out, 'meta.json'), 'w'), indent=1)

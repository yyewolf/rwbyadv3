"""Throwaway: more win-jingle stack combinations. Usage: python3 -I stacks.py <out_dir>"""
import json, os, sys
sys.path.insert(0, os.path.dirname(__file__))
from compose import *  # noqa: F401,F403  (instruments, find, timpani_swell, glock_gliss, WJ, KEN)


def layer(name, rng, cents=6):
    """One win-jingle part, slightly detuned so stacked parts beat against each other like players."""
    x = load(WJ + name + '.wav')
    c = rng.uniform(-cents, cents)
    r = Fraction(2 ** (c / 1200)).limit_denominator(2000)
    return resample_poly(x, r.denominator, r.numerator, axis=0).astype(np.float32)


def stack(m, t0, parts, rng):
    for name, g in parts:
        m.add(layer(name, rng), t0, g, pan=rng.uniform(-0.45, 0.45), human=0.01)


def render(out, seed, parts, lp=7500, build=False, finale=False, sparkle=False):
    m = Mix(6.0, seed)
    rng = np.random.default_rng(seed + 100)
    m.add(find(KEN, 'cards-pack-open-1.ogg'), 0.0, 0.55)
    t0 = 0.33
    if build:
        m.add(timpani_swell(1.6), 0.15, 0.9)
        t0 = 1.75
    m.add(find(KEN, 'card-place-3.ogg'), t0 - 0.03, 0.7)
    stack(m, t0, parts, rng)
    final = t0 + 20 * WJ_STEP  # where the held Bb chord lands in the tune
    if finale:
        m.play(cello, 46, final, 0.8)
        for n in (58, 62, 65):
            m.play(horn, n, final, 0.5)
    if sparkle:
        m.play(glock, 86, final + 0.02, 0.3, pan=0.3)
        m.play(glock, 94, final + 0.2, 0.22, pan=0.35)
    sos = butter(2, lp, 'low', fs=SR, output='sos')
    m.buf = sosfilt(sos, m.buf, axis=0).astype(np.float32)
    m.room(0.22, decay=1.1)
    m.write(out)


A = [('WinPizzicato', 0.8), ('WinVibraphone', 0.6), ('WinStrings', 0.35), ('WinNylon', 0.5)]
B = [('WinHarpsichord', 0.6), ('WinSteelDrums', 0.5), ('WinGrandPiano', 0.6)]

STACKS = [
    ('stack-a', 'previous stack A: pizzicato + vibraphone + strings + nylon guitar', dict(parts=A)),
    ('stack-b', 'previous stack B: harpsichord + steel drums + piano, darker top', dict(parts=B, lp=6000)),
    ('plucked', 'all plucked: pizzicato + nylon + muted guitar + vibraphone',
     dict(parts=[('WinPizzicato', 0.8), ('WinNylon', 0.6), ('WinMutedGuitar', 0.6), ('WinVibraphone', 0.4)])),
    ('metal', 'bright metal: steel drums + vibraphone + harpsichord',
     dict(parts=[('WinSteelDrums', 0.6), ('WinVibraphone', 0.6), ('WinHarpsichord', 0.45)], lp=8500)),
    ('tavern', 'tavern band: banjo + bandoneon + nylon + pizzicato',
     dict(parts=[('WinBanjo', 0.55), ('WinBandoneon', 0.45), ('WinNylon', 0.55), ('WinPizzicato', 0.6)])),
    ('brass', 'brassy: brass + strings + pizzicato + piano',
     dict(parts=[('WinBrass', 0.55), ('WinStrings', 0.45), ('WinPizzicato', 0.6), ('WinGrandPiano', 0.5)])),
    ('jazz', 'jazzy: jazz guitar + vibraphone + fretless bass + piano',
     dict(parts=[('WinJazzGuitar', 0.6), ('WinVibraphone', 0.55), ('WinFretless', 0.6), ('WinGrandPiano', 0.45)])),
    ('baroque', 'baroque: harpsichord + strings + pizzicato + fretless bass',
     dict(parts=[('WinHarpsichord', 0.6), ('WinStrings', 0.4), ('WinPizzicato', 0.6), ('WinFretless', 0.55)])),
    ('dreamy', 'dreamy: fantasia pad + vibraphone + nylon + pizzicato',
     dict(parts=[('WinFantasia', 0.45), ('WinVibraphone', 0.55), ('WinNylon', 0.5), ('WinPizzicato', 0.6)])),
    ('retro-under', 'a little retro underneath: pizzicato + vibraphone + quiet square wave',
     dict(parts=[('WinPizzicato', 0.8), ('WinVibraphone', 0.6), ('WinSquare', 0.18)])),
    ('full-band', 'full band: pizzicato + vibraphone + strings + nylon + brass + fretless bass',
     dict(parts=[('WinPizzicato', 0.7), ('WinVibraphone', 0.5), ('WinStrings', 0.3), ('WinNylon', 0.45),
                 ('WinBrass', 0.3), ('WinFretless', 0.5)])),
    ('a-finale', 'stack A + real horn and cello on the last chord + glockenspiel sparkle',
     dict(parts=A, finale=True, sparkle=True)),
    ('a-build', 'stack A with a real timpani swell before the card lands (legendary build-up)',
     dict(parts=A, build=True)),
    ('b-build', 'stack B with the timpani swell + horn and cello on the last chord',
     dict(parts=B, lp=6000, build=True, finale=True)),
]

if __name__ == '__main__':
    out = sys.argv[1]
    os.makedirs(out, exist_ok=True)
    meta = []
    for cid, desc, kw in STACKS:
        wav = os.path.join(out, f'{cid}.wav')
        render(wav, 1, **kw)
        meta.append({'id': cid, 'desc': desc, 'lufs': -16 if 'build' in cid else -17})
        print('ok', cid)
    json.dump(meta, open(os.path.join(out, 'meta.json'), 'w'), indent=1)

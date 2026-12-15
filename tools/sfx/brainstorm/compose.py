"""Throwaway: render pack-reveal jingle candidates. Usage: python3 -I compose.py <out_dir>"""
import json, os, sys
sys.path.insert(0, os.path.dirname(__file__))
from sampler import *

S = os.path.join(os.path.dirname(__file__), '..')
V = f'{S}/vsco/'
WJ = f'{S}/oga/dlj/loot/win-jingle/_x/winjingle/'
KEN = f'{S}/oga/dl/trade/54-casino-sound-effects-cards-dice-chips/_x/'
RPG = f'{S}/oga/dl/trade/50-rpg-sound-effects/_x/'

harp = Instrument(V + 'Strings/Harp/*.wav', r'_([A-G][#b]?\d)_')
glock = Instrument(V + 'Percussion/Glock/*.wav', r'_([A-G][#b]?\d)\.wav', octave_fix=1)
pizz = Instrument(V + 'Strings/Violin Section/Pizz/*.wav', r'_([A-G][#b]?\d)_', octave_fix=1, prefer=r'_v2_')
cello = Instrument(V + 'Strings/Cello Section/pizzT/*.wav', r'_([A-G][#b]?\d)_', octave_fix=1, prefer=r'_v2_')
horn = Instrument(V + 'Brass/F Horn/stac/*.wav', r'_([A-G][#b]?\d)_', octave_fix=1, prefer=r'_v2_')
marimba = Instrument(V + 'Percussion/Marimba/*.wav', r'_([A-G][#b]?\d)_', octave_fix=1)


def fx(path):
    for root, _, fs in os.walk(os.path.dirname(path) if os.path.isdir(os.path.dirname(path)) else KEN):
        pass
    return load(path)


def find(base, name):
    for root, _, fs in os.walk(base):
        if name in fs:
            return load(os.path.join(root, name))
    raise FileNotFoundError(name)


def timpani_swell(seconds, seed=0):
    x = load(V + 'Percussion/Timpani/Rolls/Timpani2_Roll_v5_rr1_Sum.wav')[int(1.0 * SR):]
    x = x[:int(seconds * SR)].copy()
    t = np.linspace(0, 1, len(x))[:, None]
    return x * (0.05 + 0.95 * t ** 2.2)


def glock_gliss():
    x = load(V + 'Miscellania Raw/Misc 2/glock_glisses/glock_fx_up_chromatic_fast_01.wav')
    env = np.abs(x).max(1)
    # The run ends at its loudest note; keep a short ring after it.
    peak = int(np.argmax(env[: int(2.5 * SR)]))
    return x[: peak + int(1.2 * SR)]


def harp_gliss(m, t, notes, step=0.028, vel=0.45):
    for i, n in enumerate(notes):
        m.play(harp, n, t + i * step, vel * (0.7 + 0.3 * i / len(notes)), pan=-0.3 + 0.6 * i / len(notes), human=0.003)


D_MAJ = [62, 64, 66, 67, 69, 71, 73]


def scale(lo, hi, deg=D_MAJ):
    out = []
    for o in range(-24, 36, 12):
        out += [d + o for d in deg]
    return sorted(n for n in out if lo <= n <= hi)


# --- Original motif (ours): A4 D5 A5 . G5 F#5~ over D major, glock sparkle on top. ---
B = 0.105  # one 16th at ~143 bpm
MOTIF = [(0, 69), (1, 74), (2, 81), (3.5, 79), (4, 78)]


def motif(m, t0, full=True, gain=1.0):
    for b, n in MOTIF:
        m.play(harp, n, t0 + b * B, 0.75 * gain, pan=-0.15)
        if full:
            m.play(pizz, n, t0 + b * B, 0.45 * gain, pan=0.25)
    end = t0 + 4 * B
    m.play(glock, 90, end + 0.01, 0.35 * gain, pan=0.3)       # F#6 sparkle
    m.play(glock, 93, end + B * 1.5, 0.25 * gain, pan=0.35)   # A6
    if full:
        m.play(cello, 50, t0, 0.7 * gain)            # D3 root
        m.play(cello, 50, end, 0.8 * gain)
        for n in (62, 66, 69):                       # D major horn hit on the landing note
            m.play(horn, n, end, 0.45 * gain, pan=-0.1)
    return end


def original_common(out, seed):
    m = Mix(2.0, seed)
    m.add(find(KEN, 'card-place-2.ogg'), 0.0, 0.8)
    m.play(harp, 69, 0.12, 0.55)
    m.play(harp, 74, 0.12 + B, 0.6)
    m.room(0.14)
    m.write(out)


def original_rare(out, seed):
    m = Mix(2.6, seed)
    m.add(find(KEN, 'card-slide-3.ogg'), 0.0, 0.7)
    m.add(find(KEN, 'card-place-1.ogg'), 0.18, 0.7)
    t0 = 0.22
    for b, n in MOTIF[:3]:
        m.play(harp, n, t0 + b * B, 0.7)
    m.play(glock, 93, t0 + 2 * B + 0.01, 0.35, pan=0.3)
    m.room(0.18)
    m.write(out)


def original_epic(out, seed):
    m = Mix(3.2, seed)
    m.add(find(KEN, 'cards-pack-open-1.ogg'), 0.0, 0.6)
    m.add(find(KEN, 'card-place-3.ogg'), 0.32, 0.7)
    motif(m, 0.36, full=True)
    m.room(0.2)
    m.write(out)


def original_legendary(out, seed):
    m = Mix(5.0, seed)
    m.add(find(KEN, 'cards-pack-open-2.ogg'), 0.0, 0.5)
    m.add(timpani_swell(1.6), 0.15, 0.9)
    g = glock_gliss()
    m.add(g * 0.5, 1.75 - (np.argmax(np.abs(g).max(1)) / SR), 1.0, pan=0.2, human=0)
    m.add(find(KEN, 'card-place-4.ogg'), 1.72, 0.8)
    end = motif(m, 1.75, full=True, gain=1.05)
    harp_gliss(m, end + B * 2, scale(62, 93))
    m.room(0.22, decay=1.3)
    m.write(out)


# --- win-jingle: their tune, approximate transcription (C | Eb | F | Bb). ---
WJ_STEP = 0.07
WJ_CHORDS = [  # (start step, bass, melody notes as (step, midi))
    (0, 36, [(0, 72), (1, 76), (4, 79)]),
    (8, 39, [(8, 75), (10, 79), (11, 82)]),
    (14, 41, [(14, 77), (15, 81), (17, 84)]),
    (20, 46, [(20, 86)]),
]
WJ_FINAL = (58, 62, 65, 70)


def winjingle_real(m, t0, gain=1.0):
    for start, bass, mel in WJ_CHORDS:
        m.play(cello, bass + 12, t0 + start * WJ_STEP, 0.7 * gain)
        for s, n in mel:
            m.play(harp, n - 12, t0 + s * WJ_STEP, 0.6 * gain, pan=-0.2)
            m.play(glock, n + 12 if n < 84 else n, t0 + s * WJ_STEP + 0.004, 0.22 * gain, pan=0.3)
            m.play(pizz, n, t0 + s * WJ_STEP, 0.35 * gain, pan=0.2)
    end = t0 + 20 * WJ_STEP
    for n in WJ_FINAL:
        m.play(horn, n, end, 0.45 * gain)
    harp_gliss(m, end + 0.02, [58, 62, 65, 70, 74, 77, 82], step=0.035, vel=0.4)
    return end


def wj_real(out, seed):
    m = Mix(4.0, seed)
    m.add(find(KEN, 'cards-pack-open-1.ogg'), 0.0, 0.55)
    m.add(find(KEN, 'card-place-3.ogg'), 0.3, 0.7)
    winjingle_real(m, 0.33)
    m.room(0.2, decay=1.1)
    m.write(out)


def wj_real_legendary(out, seed):
    m = Mix(5.5, seed)
    m.add(find(KEN, 'cards-pack-open-2.ogg'), 0.0, 0.5)
    m.add(timpani_swell(1.6), 0.15, 0.9)
    m.add(find(KEN, 'card-place-4.ogg'), 1.72, 0.8)
    winjingle_real(m, 1.75, 1.05)
    m.room(0.22, decay=1.3)
    m.write(out)


def wj_stacked(out, seed, parts, lp=7500):
    m = Mix(5.0, seed)
    m.add(find(KEN, 'cards-pack-open-1.ogg'), 0.0, 0.55)
    m.add(find(KEN, 'card-place-3.ogg'), 0.3, 0.7)
    for name, g in parts:
        # Each player a few ms early or late, like people, not a sequencer.
        m.add(load(WJ + name + '.wav'), 0.33, g, pan=m.rng.uniform(-0.4, 0.4), human=0.01)
    sos = butter(2, lp, 'low', fs=SR, output='sos')
    m.buf = sosfilt(sos, m.buf, axis=0).astype(np.float32)
    m.room(0.22, decay=1.1)
    m.write(out)


CANDIDATES = [
    ('wj-stack-a', 'win-jingle, stacked: pizzicato + vibraphone + strings + nylon guitar, card slap in front, one room',
     lambda o, s: wj_stacked(o, s, [('WinPizzicato', 0.8), ('WinVibraphone', 0.6), ('WinStrings', 0.35), ('WinNylon', 0.5)])),
    ('wj-stack-b', 'win-jingle, stacked: harpsichord + steel drums + piano, darker top',
     lambda o, s: wj_stacked(o, s, [('WinHarpsichord', 0.6), ('WinSteelDrums', 0.5), ('WinGrandPiano', 0.6)], lp=6000)),
    ('wj-real', 'win-jingle tune replayed on real recorded harp, glockenspiel, string pizz, cello, horn',
     wj_real),
    ('wj-real-legendary', 'same, with a timpani swell before the card lands (legendary build-up)',
     wj_real_legendary),
    ('orig-common', 'original motif, common tier: card placed + two harp notes',
     original_common),
    ('orig-rare', 'original motif, rare tier: card slide + first half of the motif + glock',
     original_rare),
    ('orig-epic', 'original motif, epic tier: full motif on harp + strings, cello root, horn on landing',
     original_epic),
    ('orig-legendary', 'original motif, legendary: timpani swell + glock run → full motif → harp glissando',
     original_legendary),
]

if __name__ == '__main__':
    out = sys.argv[1]
    os.makedirs(out, exist_ok=True)
    meta = []
    for cid, desc, fn in CANDIDATES:
        for take in (1, 2):
            wav = os.path.join(out, f'{cid}-{take}.wav')
            fn(wav, take)
            meta.append({'id': f'{cid}-{take}', 'desc': desc, 'take': take})
            print('ok', cid, take)
    json.dump(meta, open(os.path.join(out, 'meta.json'), 'w'), indent=1)

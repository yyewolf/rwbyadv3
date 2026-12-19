"""Background music candidates for the dungeon and the arena, for the audition page.

Slow sampled loops built from the same real instruments as the pack jingle, so
they belong to the same world. Each candidate is one recipe with a single take;
the owner's ★ picks the composition, and the winner is then re-id'd to its
runtime name (dungeon-music / arena-music) and published.

Every loop is rendered as two identical periods and the second is kept: each
note is laid once, humanized, and placed at t and at t + period, so the kept
period is exactly periodic and decays and room reverb flow across the seam the
way they would from a live looper.
"""
import glob
import os

from .kit import (SR, Mix, Recipe, detune, drum, guitar, load, lowpass, np, rng, src_dir,
                  vsco)

ROLLS = os.path.join(src_dir(), 'vsco', 'Percussion', 'Timpani', 'Rolls')


def perform(bars, bpm, wet, decay, plan, seed):
    """Turns a note plan into one seamless loop period.

    Plan entries are (instrument, beat, midi, gain, pan, lowpass) for notes —
    lowpass in Hz, or 0 for none — and (None, beat, clip, gain, pan, 0) for
    ready-made clips such as timpani swells.
    """
    spb = 60.0 / bpm
    period = bars * 4 * spb
    r = rng(seed, 11)
    laid = []
    for inst, beat, what, gain, pan, lp in plan:
        x = what if inst is None else inst.note(what, r.uniform(0.82, 1.06), r)
        if x is None:  # a written note outside the bank: skip, never fail
            continue
        if lp:
            x = lowpass(x, lp)
        # One shared humanized performance: both periods get the same timing,
        # velocity and sample, which is what makes the cut period periodic.
        t = beat * spb + r.normal(0.0, 0.01)
        laid.append((x, t, gain, pan))
    m = Mix(period * 2 + 1.5, seed)
    for x, t, gain, pan in laid:
        m.add(x, t, gain, pan)
        m.add(x, t + period, gain, pan)
    m.room(wet, decay)
    return m.buf[int(round(period * SR)): int(round(2 * period * SR))].copy()


def swell(seconds, which=0):
    """A timpani roll crescendo, for build-ups into phrase heads and the seam."""
    x = load(sorted(glob.glob(os.path.join(ROLLS, '*.wav')))[which])
    x = x[int(1.0 * SR): int((1.0 + seconds) * SR)].copy()
    t = np.linspace(0, 1, len(x))[:, None]
    return x * (0.04 + 0.96 * t ** 2.0)


def run(inst, beat, notes, gain, pan, step=0.5, lp=0):
    """A little run of notes on a grid: the figuration the loops are made of."""
    return [(inst, beat + i * step, n, gain, pan, lp) for i, n in enumerate(notes)]


def ostinato(inst, bars, chords, cycles, gain, pan, drop=0, lp=0):
    """An unbroken figure on the 8th-note grid, cycling through each chord's tones.

    `chords` maps a bar to its chord; `cycles` gives each chord a tone cycle
    whose length need not divide the bar, so the figure phases against the
    metre instead of ticking like a sequencer. `drop` lowers the written notes
    (the marimba doubles an octave down).
    """
    plan = []
    for b in range(bars):
        for k in range(8):
            tone = cycles[chords[b]][(8 * b + k) % len(cycles[chords[b]])]
            plan.append((inst, 4 * b + k * 0.5, tone - drop, gain, pan, lp))
    return plan


# ---------------------------------------------------------------- dungeon ---
# All three in D minor, slow, built to sit under the torch fire and the
# combat sounds. Register is low and mid; nothing bright enough to fight the
# one-shots.

def dungeon_desolate(seed):
    """72 bpm, 12 bars. Almost empty: a low pizz root per bar, harp figures
    a phrase in three, one far horn call, a timpani swell into the seam."""
    horn, cello, harp = vsco('horn'), vsco('cello'), vsco('harp')
    plan = []
    roots = [50, 50, 48, 48, 53, 53, 48, 48, 50, 50, 48, 50]  # D C F C D C D
    for b, n in enumerate(roots):
        plan.append((cello, 4 * b, n, 0.55, 0.0, 0))
    plan += run(cello, 18, [53, 53], 0.3, 0.0, 2.0)  # a heartbeat under the F bars
    for b in (2, 6, 10):  # over C
        plan += run(harp, 4 * b + 1.5, [72, 67, 64, 67], 0.3, -0.2)
    plan += run(harp, 45.5, [74, 69, 65, 69], 0.3, -0.2)  # home to Dm
    for b, notes in ((3, [62, 60]), (7, [62, 60])):  # one distant call per phrase
        plan += run(horn, 4 * b, notes, 0.26, 0.25, 1.5, 1400)
    plan.append((horn, 44, 62, 0.26, 0.25, 1400))
    plan.append((None, 44, swell(2.2), 0.5, 0.0, 0))
    return perform(12, 72, 0.2, 1.4, plan, seed)


def dungeon_pulse(seed):
    """84 bpm, 14 bars. A harp-and-marimba ostinato phasing over the bar,
    cello roots underneath, horn pickups on the last 8th of every other bar."""
    horn, cello, harp, marimba = vsco('horn'), vsco('cello'), vsco('harp'), vsco('marimba')
    chords = [b // 2 for b in range(14)]
    cycles = [[62, 65, 69, 74, 69, 65],  # Dm
              [60, 64, 67, 72, 67, 64],  # C
              [65, 69, 72, 77, 72, 69],  # F
              [60, 64, 67, 72, 67, 64]]  # C
    chord_of = [0, 1, 2, 1, 0, 1, 0]  # Dm C F C Dm C Dm
    plan = ostinato(harp, 14, [chord_of[c] for c in chords], cycles, 0.3, -0.15)
    plan += ostinato(marimba, 14, [chord_of[c] for c in chords], cycles, 0.2, 0.3, drop=12)
    roots = [50, 48, 53, 48, 50, 48, 50]
    fifths = [57, 55, 60, 55, 57, 55, 57]
    for b in range(14):
        plan.append((cello, 4 * b, roots[b // 2], 0.5, 0.0, 0))
        plan.append((cello, 4 * b + 2, fifths[b // 2], 0.32, 0.0, 0))
    thirds = [64, 65, 64, 65, 64, 65, 64]
    for b in range(1, 14, 2):  # a pickup into every other bar
        plan.append((horn, 4 * b + 3.5, thirds[(b + 1) // 2 % 7], 0.36, 0.2, 2500))
    plan.append((None, 50, swell(1.8), 0.42, 0.0, 0))
    return perform(14, 84, 0.15, 1.2, plan, seed)


def dungeon_drone(seed):
    """60 bpm, 10 bars. Near static, D phrygian: a quiet harp shiver over slow
    roots that darken to Eb, one high answer each time the bass moves."""
    horn, cello, harp = vsco('horn'), vsco('cello'), vsco('harp')
    roots = [50, 51, 48, 50, 51]  # D Eb C D Eb, ending on the bII it rises from
    shiver = [[50, 57], [51, 58], [48, 55], [50, 57], [51, 58]]
    plan = []
    for b in range(10):
        c = b // 2
        for k in range(8):
            plan.append((harp, 4 * b + k * 0.5, shiver[c][k % 2], 0.17, -0.3, 0))
        plan.append((cello, 4 * b, roots[c], 0.42, 0.0, 0))
        if c in (1, 2, 4):  # a soft echo where the bass darkens
            plan.append((cello, 4 * b + 2, roots[c], 0.25, 0.0, 0))
    plan += run(harp, 16, [74, 75, 74, 70], 0.28, 0.2, 1.0)   # the Eb answer
    plan += run(harp, 32, [74, 75, 74, 70], 0.28, 0.2, 1.0)
    plan.append((horn, 16, 62, 0.28, 0.0, 1200))
    plan.append((horn, 32, 63, 0.28, 0.0, 1200))
    plan.append((None, 36, swell(2.5), 0.48, 0.0, 0))
    return perform(10, 60, 0.22, 1.5, plan, seed)


# ------------------------------------------------------------------ arena ---
# A minor, a fifth up, tighter room, more rhythm: still far quieter than the
# combat one-shots, so the fights read over it.

def arena_drive(seed):
    """128 bpm, 20 bars. A pizzicato-and-marimba ostinato over walking roots,
    horn fifths on the phrase heads, a roll into the seam."""
    horn, cello, pizz, marimba = vsco('horn'), vsco('cello'), vsco('pizz'), vsco('marimba')
    pairs = [0, 1, 2, 3, 0, 1, 2, 3, 4, 3]  # Am F C E Am F C E Dm E
    chords = [pairs[b // 2] for b in range(20)]
    cycles = [[57, 64, 69, 76, 69, 64],  # Am
              [65, 69, 72, 77, 72, 69],  # F
              [60, 67, 72, 76, 72, 67],  # C
              [64, 68, 71, 76, 71, 68],  # E
              [62, 65, 69, 74, 69, 65]]  # Dm
    plan = ostinato(pizz, 20, chords, cycles, 0.32, 0.2)
    plan += ostinato(marimba, 20, chords, cycles, 0.18, -0.3, drop=12)
    roots = [57, 53, 48, 52, 50, 52]
    for b in range(20):
        n = roots[pairs[b // 2]]
        plan.append((cello, 4 * b, n, 0.5, 0.0, 0))
        plan.append((cello, 4 * b + 2, n, 0.32, 0.0, 0))
    for b, dyad in ((4, [65, 72]), (8, [72, 76]), (12, [71, 76]), (16, [65, 72]), (20, [71, 76])):
        for n in dyad:
            plan.append((horn, 4 * b, n, 0.4, 0.1, 0))
    plan.append((None, 28, swell(1.2), 0.32, 0.0, 0))
    plan.append((None, 60, swell(1.2), 0.32, 0.0, 0))
    plan.append((None, 74, swell(2.2), 0.5, 0.0, 0))
    return perform(20, 128, 0.13, 1.1, plan, seed)


def arena_stalk(seed):
    """100 bpm, 16 bars. Half-time menace: a syncopated cello pulse, marimba
    ticks on the off-beats, a ghostly harp phrase and horn dyads, four bars
    each of Am, F, Am, E."""
    horn, cello, harp, marimba = vsco('horn'), vsco('cello'), vsco('harp'), vsco('marimba')
    roots = [57, 53, 57, 52]
    ticks = [64, 69, 64, 71]
    plan = []
    for b in range(16):
        c = b // 4
        plan.append((cello, 4 * b, roots[c], 0.5, 0.0, 0))
        plan.append((cello, 4 * b + 2.5, roots[c], 0.4, 0.0, 0))
        for k in range(4):
            plan.append((marimba, 4 * b + k + 0.5, ticks[c], 0.15, 0.35, 0))
    plan += run(harp, 4.5, [76, 72, 69], 0.28, -0.25, 1.5)
    plan += run(harp, 16.5, [77, 69, 72], 0.28, -0.25, 1.5)
    plan += run(harp, 32.5, [76, 74, 69], 0.28, -0.25, 1.5)
    plan += run(harp, 48.5, [76, 71, 68], 0.28, -0.25, 1.5)
    plan.append((horn, 0, 57, 0.3, 0.15, 0))
    plan += [(horn, 16, n, 0.34, 0.15, 0) for n in (72, 76)]
    plan += [(horn, 48, n, 0.34, 0.15, 0) for n in (71, 76)]
    plan.append((None, 14.5, swell(1.5), 0.38, 0.0, 0))
    plan.append((None, 46.5, swell(1.5), 0.38, 0.0, 0))
    plan.append((None, 60, swell(2.2), 0.48, 0.0, 0))
    return perform(16, 100, 0.18, 1.3, plan, seed)


def arena_march(seed):
    """112 bpm, 18 bars. Horn calls lead, two bars each, over a driving pizz
    ostinato; the last call rises straight into the seam."""
    horn, cello, pizz, marimba = vsco('horn'), vsco('cello'), vsco('pizz'), vsco('marimba')
    pairs = [0, 1, 0, 2, 0, 1, 0, 2, 2]  # Am F Am E Am F Am E E
    chords = [pairs[b // 2] for b in range(18)]
    cycles = [[57, 64, 69, 64],  # Am
              [65, 69, 72, 69],  # F
              [64, 68, 71, 68]]  # E
    plan = ostinato(pizz, 18, chords, cycles, 0.28, 0.25)
    plan += ostinato(marimba, 18, chords, cycles, 0.18, -0.3, drop=12)
    roots = [57, 53, 52]
    for b in range(18):
        n = roots[pairs[b // 2]]
        plan.append((cello, 4 * b, n, 0.5, 0.0, 0))
        plan.append((cello, 4 * b + 2, n, 0.32, 0.0, 0))
    calls = [[72, 76, 74], [77, 76, 72], [74, 72, 71], [76, 71, 74],
             [72, 74, 76], [77, 74, 72], [76, 74, 72], [76, 71, 74], [71, 74, 76]]
    for k, call in enumerate(calls):
        plan += run(horn, 8 * k, call, 0.45, -0.1, 1.0)
    plan.append((None, 24, swell(1.4), 0.35, 0.0, 0))
    plan.append((None, 56, swell(1.4), 0.35, 0.0, 0))
    plan.append((None, 66, swell(2.2), 0.52, 0.0, 0))
    return perform(18, 112, 0.14, 1.1, plan, seed)


# -------------------------------------------------------------------- rock ---
# The owner's note after hearing the string loops: RWBY leans rock. These mix
# a real drum kit and a distorted electric guitar (both CC0) with the existing
# orchestral layers, still at music loudness so fights read over them.

def pluck(x, decay, hold=0.0):
    """A plucked-string shape on top of the bank's flat sustain: the sample's
    own pick attack, then an exponential fall over `decay` seconds (after
    `hold`), so notes bloom and die like playing instead of droning."""
    n = int((hold + 3 * decay) * SR)
    x = x[:n].copy()
    t = np.arange(len(x)) / SR
    g = np.exp(-4.6 * np.maximum(0.0, t - hold) / max(decay, 1e-3))
    return (x * g[:, None]).astype(np.float32)


def chug(inst, beat, n, gain, pan, r):
    """A palm-muted hit: the soft layer, darkened and fallen over ~90 ms."""
    x = inst.note(n, 0.35, r)
    return (None, beat, pluck(lowpass(x, 2400), 0.09, 0.02), gain, pan, 0)


def chord(inst, beat, notes, gain, pan, decay, r, cents=0.0):
    """A power chord: root, fifth and octave strummed low to high like a hand,
    on the loud layer, decaying over `decay` seconds. `cents` detunes the take,
    so a second take a few cents away doubles it into one wide guitar."""
    out = []
    for i, n in enumerate(notes):
        x = inst.note(n, 0.8, r)
        if cents:
            x = detune(x, cents)
        out.append((None, beat + i * 0.012, pluck(lowpass(x, 5500), decay, 0.15), gain, pan, 0))
    return out


def groove(bars, plan, r, kick, hats='hat', hg=0.28, sg=0.8, kg=0.95):
    """The rock drum backbone: kick pattern and snare backbeat per bar, hats
    on the 8ths with accents on the counts. kick = [(beat, gain), ...]."""
    for b in range(bars):
        for beat, g in kick:
            plan.append((None, 4 * b + beat, drum('kick', r), g * kg, 0.0, 0))
        plan.append((None, 4 * b + 1, drum('snare', r), sg, 0.05, 0))
        plan.append((None, 4 * b + 3, drum('snare', r), sg, 0.05, 0))
        for k in range(8):
            kind = hats if k % 2 == 0 else 'hat-soft'
            plan.append((None, 4 * b + k * 0.5, drum(kind, r), hg if k % 2 == 0 else hg * 0.7, -0.15, 0))


# ------------------------------------------------------------------ arena ---

def arena_rock(seed):
    """140 bpm, 20 bars. Driving: chugs on every 8th, power chords with a horn
    fifth on the chord changes, rock backbeat, tom fills into the seams."""
    horn, gtr, r = vsco('horn'), guitar(), rng(seed, 11)
    pairs = [0, 1, 2, 3, 0, 1, 2, 3, 4, 3]  # Am F C E Am F C E Dm E
    roots = {0: 45, 1: 41, 2: 36, 3: 40, 4: 38}
    chords = {0: [45, 52, 57], 1: [41, 48, 53], 2: [36, 43, 48], 3: [40, 47, 52], 4: [38, 45, 50]}
    horns = {0: (72, 76), 1: (65, 72), 2: (72, 76), 3: (71, 76), 4: (62, 74)}
    plan = []
    for b in range(20):
        c = pairs[b // 2]
        for k in range(8):  # the chug engine, on every 8th
            plan.append(chug(gtr, 4 * b + k * 0.5, roots[c], 0.3, 0.0, r))
        if b % 2 == 0:  # chord change: a doubled power chord + horn fifth
            plan += chord(gtr, 4 * b, chords[c], 0.32, -0.15, 0.5, r, cents=-4)
            plan += chord(gtr, 4 * b, chords[c], 0.32, 0.15, 0.5, r, cents=4)
            for n in horns[c]:
                plan.append((horn, 4 * b, n, 0.3, 0.1, 0))
    groove(20, plan, r, [(0.0, 1.0), (1.5, 0.8), (3.5, 0.6)])
    plan.append((None, 0, drum('crash', r), 0.45, 0.1, 0))
    plan.append((None, 32, drum('crash', r), 0.45, 0.1, 0))
    for i, kind in enumerate(('tom-hi', 'tom-hi', 'tom-lo', 'tom-lo')):
        plan.append((None, 62 + i * 0.5, drum(kind, r), 0.5, 0.0, 0))
    for i, kind in enumerate(('tom-hi', 'tom-lo', 'tom-lo')):
        plan.append((None, 78 + i * 0.5, drum(kind, r), 0.55, 0.0, 0))
    plan.append((None, 56, swell(1.5), 0.4, 0.0, 0))
    plan.append((None, 76, swell(2.2), 0.5, 0.0, 0))
    return perform(20, 140, 0.1, 0.9, plan, seed)


def arena_anthem(seed):
    """126 bpm, 20 bars. Half-time: pulsing power chords, a horn call over
    each pair, big backbeat, the show's orchestral-rock shape."""
    horn, gtr, r = vsco('horn'), guitar(), rng(seed, 11)
    pairs = [0, 1, 2, 3, 0, 1, 2, 3, 4, 3]  # Am F C E Am F C E Dm E
    chords = {0: [45, 52, 57], 1: [41, 48, 53], 2: [36, 43, 48], 3: [40, 47, 52], 4: [38, 45, 50]}
    calls = [[76, 72, 74], [77, 76, 72], [79, 76, 72], [76, 71, 74],
             [76, 72, 74], [77, 76, 72], [76, 72, 74], [76, 71, 74],
             [74, 70, 71], [76, 71, 74]]
    plan = []
    for b in range(20):
        c = pairs[b // 2]
        for half in (0, 2):  # pulsing half notes, not a sustained wall
            plan += chord(gtr, 4 * b + half, chords[c], 0.36, -0.12, 0.7, r, cents=-4)
            plan += chord(gtr, 4 * b + half, chords[c], 0.36, 0.12, 0.7, r, cents=4)
    for k, call in enumerate(calls):
        plan += run(horn, 8 * k, call, 0.32, -0.1, 1.0)
    groove(20, plan, r, [(0.0, 1.0), (2.5, 0.7)], hats='hat-soft', hg=0.22)
    plan.append((None, 0, drum('crash', r), 0.45, 0.1, 0))
    plan.append((None, 32, drum('crash', r), 0.45, 0.1, 0))
    plan.append((None, 76, swell(2.2), 0.5, 0.0, 0))
    return perform(20, 126, 0.12, 1.0, plan, seed)


# ---------------------------------------------------------------- dungeon ---

def dungeon_rock(seed):
    """90 bpm, 14 bars. Dark half-time in D minor with the Bb colour: chugs
    under long power chords, timpani marking the changes, hats far back."""
    horn, gtr, r = vsco('horn'), guitar(), rng(seed, 11)
    pairs = [0, 1, 2, 0, 1, 2, 0]  # Dm Bb C Dm Bb C Dm
    chords = {0: [38, 45, 50], 1: [46, 53, 58], 2: [36, 43, 48]}
    horns = {0: 62, 1: 74, 2: 72}
    plan = []
    for b in range(14):
        c = pairs[b // 2]
        for k in range(8):
            plan.append(chug(gtr, 4 * b + k * 0.5, chords[c][0], 0.28, 0.0, r))
        if b % 2 == 0:
            plan += chord(gtr, 4 * b, chords[c], 0.3, -0.12, 0.8, r, cents=-4)
            plan += chord(gtr, 4 * b, chords[c], 0.3, 0.12, 0.8, r, cents=4)
            plan.append((horn, 4 * b, horns[c], 0.3, 0.0, 2000))
            plan.append((None, 4 * b, swell(1.0), 0.35, 0.0, 0))
    groove(14, plan, r, [(0.0, 1.0), (2.5, 0.75)], hats='hat-soft', hg=0.16, sg=0.7)
    plan.append((None, 0, drum('crash', r), 0.4, 0.1, 0))
    plan.append((None, 52, swell(2.5), 0.5, 0.0, 0))
    return perform(14, 90, 0.15, 1.2, plan, seed)


def dungeon_doom(seed):
    """80 bpm, 14 bars. Sludge: kick pushes the one and the and-of-two, long
    power chords darken to Eb, tom-heavy, a big roll into the seam."""
    horn, gtr, r = vsco('horn'), guitar(), rng(seed, 11)
    pairs = [0, 0, 1, 1, 0, 2, 0]  # Dm Dm Eb Eb Dm C Dm
    chords = {0: [38, 45, 50], 1: [39, 46, 51], 2: [36, 43, 48]}
    horns = {0: 62, 1: 63, 2: 60}
    plan = []
    for b in range(14):
        c = pairs[b // 2]
        for k in range(8):
            plan.append(chug(gtr, 4 * b + k * 0.5, chords[c][0], 0.32, 0.0, r))
        if b % 2 == 0:
            plan += chord(gtr, 4 * b, chords[c], 0.34, -0.12, 1.1, r, cents=-4)
            plan += chord(gtr, 4 * b, chords[c], 0.34, 0.12, 1.1, r, cents=4)
            plan.append((horn, 4 * b, horns[c], 0.32, 0.0, 1500))
    groove(14, plan, r, [(0.0, 1.0), (0.75, 0.7), (2.5, 0.85)], hats='hat-soft', hg=0.15)
    plan.append((None, 0, drum('crash', r), 0.42, 0.1, 0))
    plan.append((None, 32, drum('crash', r), 0.42, 0.1, 0))
    for b in (2, 6, 10):  # a low tom doubling the downbeat of darker bars
        plan.append((None, 4 * b, drum('tom-lo', r), 0.45, 0.0, 0))
    plan.append((None, 54.5, swell(2.5), 0.52, 0.0, 0))
    return perform(14, 80, 0.15, 1.3, plan, seed)


RECIPES = [
    Recipe('dungeon-desolate', 'music', 'music', 1, True, dungeon_desolate,
           'MY CALL, dungeon: near empty, a root a bar and far horn calls'),
    Recipe('dungeon-pulse', 'music', 'music', 1, True, dungeon_pulse,
           'MY CALL, dungeon: a harp and marimba ostinato under everything'),
    Recipe('dungeon-drone', 'music', 'music', 1, True, dungeon_drone,
           'MY CALL, dungeon: a static phrygian shiver, closest to the ambience'),
    Recipe('arena-drive', 'music', 'music', 1, True, arena_drive,
           'MY CALL, arena: a driving ostinato with horn fifths on the phrase heads'),
    Recipe('arena-stalk', 'music', 'music', 1, True, arena_stalk,
           'MY CALL, arena: half-time menace, ticks and a ghostly harp'),
    Recipe('arena-march', 'music', 'music', 1, True, arena_march,
           'MY CALL, arena: horn calls lead over a driving ostinato'),
    Recipe('arena-rock', 'music', 'music', 1, True, arena_rock,
           'MY CALL, arena, rock: chugs and a backbeat, power chords with horn on the changes'),
    Recipe('arena-anthem', 'music', 'music', 1, True, arena_anthem,
           'MY CALL, arena, rock: half-time power chords under a horn call, orchestral-rock'),
    Recipe('dungeon-rock', 'music', 'music', 1, True, dungeon_rock,
           'MY CALL, dungeon, rock: dark half-time, chugs under long chords and timpani'),
    Recipe('dungeon-doom', 'music', 'music', 1, True, dungeon_doom,
           'MY CALL, dungeon, rock: sludge half-time, long chords darkening to Eb'),
]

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

from .kit import (SR, Mix, Recipe, amp, detune, drum, guitar, load, lowpass, np, pitch, rng,
                  src_dir, vibrato, vsco)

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
    """A palm-muted hit: the DI through a cranked amp, cabinet-darkened,
    falling over ~110 ms. gain is the part's accent — vary it per hit."""
    x = inst.note(n, 0.5, r)
    return (None, beat, pluck(amp(x, 14, 60, 3000), 0.11, 0.02), gain, pan, 0)


def chord(inst, beat, notes, gain, pan, decay, r, cents=0.0):
    """A power chord: root, fifth and octave strummed low to high like a hand,
    through a medium-drive amp, decaying over `decay` seconds. `cents`
    detunes the take, so a second take a few cents away doubles it into one
    wide guitar."""
    out = []
    for i, n in enumerate(notes):
        x = inst.note(n, 0.8, r)
        if cents:
            x = detune(x, cents)
        out.append((None, beat + i * 0.012, pluck(amp(x, 7, 60, 4500), decay, 0.12), gain, pan, 0))
    return out


def bass(inst, beat, n, gain, pan, r):
    """The bass voice: the same DI an octave down through a low-drive amp.
    The bank stops at C2, so sample an octave up and pull it down."""
    x = pitch(inst.note(n + 12, 0.6, r), -12)[:int(1.3 * SR)]
    return (None, beat, pluck(amp(x, 4, 40, 1400), 0.7, 0.25), gain, pan, 0)


def lead(inst, beat, n, beats, spb, gain, pan, r):
    """A lead-guitar note: cranked amp, cabinet open enough to sing, vibrato,
    ringing for `beats` then falling."""
    x = inst.note(n, 0.85, r)[:int((beats * spb + 1.0) * SR)]
    hold = max(0.06, beats * spb - 0.22)
    return (None, beat, pluck(vibrato(amp(x, 9, 70, 5200)), 0.3, hold), gain, pan, 0)


def arp(harp, beat, notes, gain, pan, lp):
    """A harp arpeggio, one note per 8th: the delicate counter-voice of a verse."""
    return [(harp, beat + i * 0.5, n, gain, pan, lp) for i, n in enumerate(notes)]


def drums(plan, r, bar, kick, snare, hats=None, hg=0.25):
    """One bar of kit: kick = [(offset, gain)], snare = [(offset, gain)],
    hats on the 8ths when a kind is given."""
    for off, g in kick:
        plan.append((None, 4 * bar + off, drum('kick', r), g, 0.0, 0))
    for off, g in snare:
        plan.append((None, 4 * bar + off, drum('snare', r), g, 0.05, 0))
    if hats:
        for k in range(8):
            plan.append((None, 4 * bar + k * 0.5, drum(hats, r),
                         hg if k % 2 == 0 else hg * 0.7, -0.15, 0))


def chugs(plan, inst, r, bar, n, loud=0.3):
    """One bar of the chug engine on every 8th, accents on the counts."""
    for k in range(8):
        plan.append(chug(inst, 4 * bar + k * 0.5, n,
                         loud + 0.06 if k == 0 else (loud if k % 2 == 0 else loud * 0.83), 0.0, r))


def bass_bar(plan, inst, r, bar, n, gain, pattern=((0, 1), (1.5, 0.5), (2.5, 1), (3.5, 0.5))):
    for off, _beats in pattern:
        plan.append(bass(inst, 4 * bar + off, n, gain, 0.0, r))


def fill(plan, r, beat, kinds, step=0.25, g0=0.45, g1=0.85):
    """A rising drum fill into a section change."""
    for i, kind in enumerate(kinds):
        g = g0 + (g1 - g0) * i / max(len(kinds) - 1, 1)
        plan.append((None, beat + i * step, drum(kind, r), g, 0.0, 0))


def wide(plan, inst, r, beat, notes, gain, pan, decay):
    """A doubled power chord: two takes a few cents apart, panned wide."""
    plan += chord(inst, beat, notes, gain, pan - 0.14, decay, r, cents=-4)
    plan += chord(inst, beat, notes, gain, pan + 0.14, decay, r, cents=4)


# ------------------------------------------------------------------ arena ---

def arena_rock(seed):
    """140 bpm, 20 bars, A minor. Song form: a restrained verse (bass, dark
    chugs, harp arps), a building pre-chorus, an explosive chorus where the
    lead guitar sings the hook over doubled power chords, a retreat, then the
    bigger final chorus into the seam."""
    horn, harp, gtr, r = vsco('horn'), vsco('harp'), guitar(), rng(seed, 11)
    spb = 60 / 140
    # (power chord, bass root) per chord; the key of each dict is the chug root.
    AM, F, C, G = (45, [45, 52, 57], 33), (41, [41, 48, 53], 29), (36, [36, 43, 48], 36), (43, [43, 50, 55], 31)
    # The hook: a two-bar phrase, re-voiced to fit each chorus chord.
    hook = {
        45: [(0, 76, 1), (1, 72, .5), (1.5, 74, .5), (2, 76, 1.5), (3.5, 79, .5),
             (4, 77, 1), (5, 76, .5), (5.5, 74, .5), (6, 76, 1), (7, 72, 1)],
        41: [(0, 77, 1), (1, 74, .5), (1.5, 76, .5), (2, 77, 1.5), (3.5, 81, .5),
             (4, 77, 1), (5, 76, .5), (5.5, 74, .5), (6, 76, 1), (7, 74, 1)],
        36: [(0, 76, 1), (1, 72, .5), (1.5, 74, .5), (2, 76, 1.5), (3.5, 79, .5),
             (4, 74, 1), (5, 72, .5), (5.5, 71, .5), (6, 72, 1), (7, 72, 1)],
        43: [(0, 74, 1), (1, 71, .5), (1.5, 74, .5), (2, 76, 1.5), (3.5, 79, .5),
             (4, 78, 1), (5, 76, .5), (5.5, 74, .5), (6, 71, 1), (7, 74, 1)],
    }
    plan = []
    # Verse (bars 0-3): restrained — bass and dark chugs, the harp carries it.
    for b, root in enumerate((45, 45, 41, 43)):
        chugs(plan, gtr, r, b, root, loud=0.2)
        bass_bar(plan, gtr, r, b, {45: 33, 41: 29, 43: 31}[root], 0.42)
        drums(plan, r, b, [(0, 0.75), (2.5, 0.6)], [(3, 0.5)], hats='hat-soft', hg=0.13)
    plan += arp(harp, 0, [57, 60, 64, 69, 64, 60, 57, 64], 0.2, -0.25, 2500)
    plan += arp(harp, 4, [57, 60, 64, 69, 64, 60, 57, 64], 0.2, -0.25, 2500)
    plan += arp(harp, 8, [53, 57, 60, 65, 60, 57, 53, 60], 0.2, -0.25, 2500)
    plan += arp(harp, 12, [55, 59, 62, 67, 62, 59, 55, 62], 0.2, -0.25, 2500)
    # Pre-chorus (bars 4-5): the engine wakes up, a fill and a roll lift it.
    for b, root in ((4, 41), (5, 43)):
        chugs(plan, gtr, r, b, root, loud=0.28)
        bass_bar(plan, gtr, r, b, {41: 29, 43: 31}[root], 0.45)
        drums(plan, r, b, [(0, 0.8), (1.5, 0.7), (2.5, 0.8)], [(1, 0.7), (3, 0.7)], hats='hat', hg=0.2)
    fill(plan, r, 22.75, ('snare', 'snare', 'tom-hi', 'tom-lo', 'tom-lo'))
    plan.append((None, 20, swell(1.2), 0.4, 0.0, 0))
    # Chorus (bars 6-13): doubled power chords, the lead sings the hook,
    # the horn doubles its long notes, full kit, crashes on the turns.
    for bar, root in ((6, 45), (8, 41), (10, 36), (12, 43)):
        c = {45: AM, 41: F, 36: C, 43: G}[root]
        wide(plan, gtr, r, 4 * bar, c[1], 0.42, 0.0, 0.55)
        wide(plan, gtr, r, 4 * bar + 2, c[1], 0.34, 0.0, 0.4)
        for bb in (bar, bar + 1):
            chugs(plan, gtr, r, bb, root, loud=0.34)
            bass_bar(plan, gtr, r, bb, c[2], 0.48)
            drums(plan, r, bb, [(0, 0.95), (1.5, 0.75), (2.5, 0.85), (3.5, 0.5)],
                  [(1, 0.85), (3, 0.85)], hats='hat', hg=0.28)
        for off, n, beats in hook[root]:
            plan.append(lead(gtr, 8 * bar + off, n, beats, spb, 0.34, 0.12, r))
        plan.append((horn, 4 * bar + 2, hook[root][3][1], 0.22, -0.1, 0))
    plan.append((None, 24, drum('crash', r), 0.5, 0.1, 0))
    plan.append((None, 40, drum('crash', r), 0.5, 0.1, 0))
    fill(plan, r, 54.5, ('tom-hi', 'tom-hi', 'tom-lo', 'tom-lo'), step=0.4)
    # Verse 2 (bars 14-15): the retreat — drop back to the verse texture.
    for b, root in ((14, 45), (15, 41)):
        chugs(plan, gtr, r, b, root, loud=0.18)
        bass_bar(plan, gtr, r, b, {45: 33, 41: 29}[root], 0.4)
        drums(plan, r, b, [(0, 0.65)], [(3, 0.45)], hats='hat-soft', hg=0.11)
    plan += arp(harp, 56, [57, 60, 64, 69, 64, 60, 57, 64], 0.16, -0.25, 2500)
    plan += arp(harp, 60, [53, 57, 60, 65, 60, 57, 53, 60], 0.16, -0.25, 2500)
    # Pre-chorus 2 (bars 16-17), then the final chorus, bigger.
    for b, root in ((16, 41), (17, 43)):
        chugs(plan, gtr, r, b, root, loud=0.28)
        bass_bar(plan, gtr, r, b, {41: 29, 43: 31}[root], 0.45)
        drums(plan, r, b, [(0, 0.8), (1.5, 0.7), (2.5, 0.8)], [(1, 0.7), (3, 0.7)], hats='hat', hg=0.2)
    fill(plan, r, 70.75, ('snare', 'snare', 'tom-hi', 'tom-lo', 'tom-lo'))
    plan.append((None, 68, swell(1.5), 0.45, 0.0, 0))
    for off, n, beats in hook[45][:5]:
        plan.append(lead(gtr, 72 + off, n, beats, spb, 0.34, 0.12, r))
    plan.append(lead(gtr, 76, 77, 1, spb, 0.34, 0.12, r))
    plan.append(lead(gtr, 77.5, 76, 0.5, spb, 0.34, 0.12, r))
    plan.append(lead(gtr, 78, 81, 2, spb, 0.36, 0.12, r))
    plan.append((horn, 78, 79, 0.28, -0.1, 0))
    wide(plan, gtr, r, 72, AM[1], 0.42, 0.0, 0.55)
    wide(plan, gtr, r, 76, G[1], 0.4, 0.0, 0.6)
    wide(plan, gtr, r, 78, AM[1], 0.5, 0.0, 2.2)
    for bb in (18, 19):
        chugs(plan, gtr, r, bb, 45 if bb == 18 else 43, loud=0.34)
        bass_bar(plan, gtr, r, bb, 33 if bb == 18 else 31, 0.48)
        drums(plan, r, bb, [(0, 0.95), (1.5, 0.75), (2.5, 0.85), (3.5, 0.5)],
              [(1, 0.85), (3, 0.85)], hats='hat', hg=0.28)
    plan.append((None, 72, drum('crash', r), 0.5, 0.1, 0))
    plan.append((None, 78, drum('crash', r), 0.55, 0.1, 0))
    fill(plan, r, 78.75, ('snare', 'snare', 'snare', 'snare'), g0=0.5, g1=0.9)
    bass_bar(plan, gtr, r, 19, 31, 0.48)
    plan.append(bass(gtr, 78, 33, 0.5, 0.0, r))
    plan.append((None, 77, swell(2.2), 0.5, 0.0, 0))
    return perform(20, 140, 0.1, 0.9, plan, seed)


def arena_anthem(seed):
    """126 bpm, 20 bars, A minor. Symphonic power: an elegant verse of harp
    and horn, marimba ticks building the pre-chorus, then a half-time chorus
    where horn and lead guitar cry the anthem in unison over pulsing chords."""
    horn, harp, marc, glock, gtr, r = vsco('horn'), vsco('harp'), vsco('marimba'), vsco('glock'), guitar(), rng(seed, 11)
    spb = 60 / 126
    AM, F, C, G = (45, [45, 52, 57], 33), (41, [41, 48, 53], 29), (36, [36, 43, 48], 36), (43, [43, 50, 55], 31)
    E = (40, [40, 47, 52], 28)
    # The anthem: a two-bar horn phrase per chorus chord, lead in unison.
    anthem = {
        45: [(0, 76, 1.5), (1.5, 72, .5), (2, 74, 1.5), (3.5, 76, .5), (4, 79, 1.5), (5.5, 76, .5), (6, 74, 2)],
        41: [(0, 77, 1.5), (1.5, 76, .5), (2, 74, 1.5), (3.5, 77, .5), (4, 81, 2), (6, 79, 2)],
        36: [(0, 79, 1), (1, 76, 1), (2, 72, 1.5), (3.5, 76, .5), (4, 79, 1.5), (5.5, 76, .5), (6, 74, 2)],
        43: [(0, 74, 1.5), (1.5, 71, .5), (2, 74, 1.5), (3.5, 78, .5), (4, 79, 2), (6, 74, 2)],
    }
    plan = []
    # Verse (bars 0-3): harp arps, low horn stabs, light kit, no guitar yet.
    for b, c in enumerate((AM, F, C, E)):
        bass_bar(plan, gtr, r, b, c[2], 0.4, pattern=((0, 2), (2.5, 1)))
        drums(plan, r, b, [(0, 0.7), (2.5, 0.55)], [(3, 0.45)], hats='hat-soft', hg=0.12)
        plan.append((horn, 4 * b, {45: 57, 41: 65, 36: 60, 40: 64}[c[0]], 0.24, 0.1, 2400))
    plan += arp(harp, 0, [57, 60, 64, 69, 64, 60, 57, 64], 0.24, -0.2, 2500)
    plan += arp(harp, 4, [53, 57, 60, 65, 60, 57, 53, 60], 0.24, -0.2, 2500)
    plan += arp(harp, 8, [60, 64, 67, 72, 67, 64, 60, 67], 0.24, -0.2, 2500)
    plan += arp(harp, 12, [64, 68, 71, 76, 71, 68, 64, 71], 0.24, -0.2, 2500)
    # Pre-chorus (bars 4-5): marimba ticks and the chug engine enter.
    for b, c in ((4, F), (5, G)):
        chugs(plan, gtr, r, b, c[0], loud=0.22)
        bass_bar(plan, gtr, r, b, c[2], 0.44)
        drums(plan, r, b, [(0, 0.8), (1.5, 0.7), (2.5, 0.8)], [(1, 0.65), (3, 0.65)], hats='hat', hg=0.18)
        marc_n = c[0] + 12
        for k in range(8):
            plan.append((marc, 4 * b + k * 0.5, marc_n if k % 2 == 0 else marc_n + 7, 0.2, 0.2, 0))
    fill(plan, r, 22.75, ('snare', 'snare', 'tom-hi', 'tom-lo', 'tom-lo'))
    plan.append((None, 18, swell(1.4), 0.42, 0.0, 0))
    # Chorus (bars 6-13): half-time power, horn and lead cry in unison.
    for bar, root in ((6, 45), (8, 41), (10, 36), (12, 43)):
        c = {45: AM, 41: F, 36: C, 43: G}[root]
        for half in (0, 2):
            wide(plan, gtr, r, 4 * bar + half, c[1], 0.4, 0.0, 0.8)
        for bb in (bar, bar + 1):
            chugs(plan, gtr, r, bb, root, loud=0.28)
            bass_bar(plan, gtr, r, bb, c[2], 0.46)
            drums(plan, r, bb, [(0, 1.0), (2.5, 0.8)], [(2, 0.9)], hats='hat-soft', hg=0.22)
        for off, n, beats in anthem[root]:
            plan.append((horn, 8 * bar + off, n, 0.28, -0.12, 0))
            plan.append(lead(gtr, 8 * bar + off, n, beats, spb, 0.3, 0.12, r))
    plan.append((None, 24, drum('crash', r), 0.5, 0.1, 0))
    plan.append((None, 40, drum('crash', r), 0.5, 0.1, 0))
    fill(plan, r, 54.5, ('tom-hi', 'tom-hi', 'tom-lo', 'tom-lo'), step=0.45)
    # Verse 2 (bars 14-15): back to the elegant texture.
    for b, c in ((14, AM), (15, F)):
        bass_bar(plan, gtr, r, b, c[2], 0.38, pattern=((0, 2), (2.5, 1)))
        drums(plan, r, b, [(0, 0.6)], [(3, 0.4)], hats='hat-soft', hg=0.1)
    plan += arp(harp, 56, [57, 60, 64, 69, 64, 60, 57, 64], 0.2, -0.2, 2500)
    plan += arp(harp, 60, [53, 57, 60, 65, 60, 57, 53, 60], 0.2, -0.2, 2500)
    # Pre-chorus 2 (bars 16-17), then the final call, biggest.
    for b, c in ((16, F), (17, G)):
        chugs(plan, gtr, r, b, c[0], loud=0.22)
        bass_bar(plan, gtr, r, b, c[2], 0.44)
        drums(plan, r, b, [(0, 0.8), (1.5, 0.7), (2.5, 0.8)], [(1, 0.65), (3, 0.65)], hats='hat', hg=0.18)
    fill(plan, r, 70.75, ('snare', 'snare', 'tom-hi', 'tom-lo', 'tom-lo'))
    plan.append((None, 66, swell(1.5), 0.45, 0.0, 0))
    for off, n, beats in anthem[45][:5]:
        plan.append((horn, 72 + off, n, 0.3, -0.12, 0))
        plan.append(lead(gtr, 72 + off, n, beats, spb, 0.32, 0.12, r))
    plan.append((horn, 74, 81, 0.3, -0.12, 0))
    plan.append(lead(gtr, 74, 81, 3, spb, 0.34, 0.12, r))
    for b, n in ((74, 81), (74.5, 84), (75, 88)):
        plan.append((glock, b, n, 0.16, 0.25, 0))
    wide(plan, gtr, r, 72, AM[1], 0.4, 0.0, 0.9)
    wide(plan, gtr, r, 76, G[1], 0.38, 0.0, 1.0)
    wide(plan, gtr, r, 76.5, AM[1], 0.5, 0.0, 2.4)
    for bb in (18, 19):
        chugs(plan, gtr, r, bb, 45 if bb == 18 else 43, loud=0.28)
        bass_bar(plan, gtr, r, bb, 33 if bb == 18 else 31, 0.46)
        drums(plan, r, bb, [(0, 1.0), (2.5, 0.8)], [(2, 0.9)], hats='hat-soft', hg=0.22)
    plan.append((None, 72, drum('crash', r), 0.5, 0.1, 0))
    plan.append((None, 76.5, drum('crash', r), 0.55, 0.1, 0))
    fill(plan, r, 78.75, ('snare', 'snare', 'snare', 'snare'), g0=0.5, g1=0.9)
    plan.append((None, 75, swell(2.4), 0.5, 0.0, 0))
    return perform(20, 126, 0.12, 1.0, plan, seed)


# ---------------------------------------------------------------- dungeon ---

def dungeon_rock(seed):
    """90 bpm, 14 bars, D minor. Dark alternative: a sparse verse with a
    melancholic lead over low horns, toms building the pre-chorus, then a
    half-time chorus where the lead sings the sad hook over big chords."""
    horn, gtr, r = vsco('horn'), guitar(), rng(seed, 11)
    spb = 60 / 90
    DM, BB, C = (38, [38, 45, 50], 26), (46, [46, 53, 58], 34), (36, [36, 43, 48], 36)
    plan = []
    # Verse (bars 0-3): sparse and dark — bass, quiet chugs, low horns, no hats.
    for b, c in enumerate((DM, DM, BB, C)):
        chugs(plan, gtr, r, b, c[0], loud=0.2)
        bass_bar(plan, gtr, r, b, c[2], 0.42, pattern=((0, 2), (2.5, 1)))
        drums(plan, r, b, [(0, 0.9), (2.5, 0.7)], [(2, 0.5)])
        plan.append((horn, 4 * b, {38: 50, 46: 58, 36: 48}[c[0]], 0.26, 0.0, 1800))
    plan.append(lead(gtr, 5, 62, 1.5, spb, 0.3, 0.1, r))
    plan.append(lead(gtr, 6.5, 65, 1, spb, 0.3, 0.1, r))
    plan.append(lead(gtr, 7, 64, 1, spb, 0.3, 0.1, r))
    plan.append(lead(gtr, 13, 60, 1.5, spb, 0.3, 0.1, r))
    plan.append(lead(gtr, 14.5, 62, 1, spb, 0.3, 0.1, r))
    plan.append(lead(gtr, 15, 65, 1, spb, 0.3, 0.1, r))
    # Pre-chorus (bars 4-5): toms take over, a fill and a roll lift it.
    for b, c in ((4, DM), (5, C)):
        chugs(plan, gtr, r, b, c[0], loud=0.28)
        bass_bar(plan, gtr, r, b, c[2], 0.45)
        drums(plan, r, b, [(0, 0.85), (1.5, 0.7), (2.5, 0.85)], [(1, 0.6), (3, 0.6)])
    for k in range(8):
        plan.append((None, 16 + k * 0.5, drum('tom-lo', r), 0.4, 0.0, 0))
    fill(plan, r, 22.75, ('snare', 'snare', 'tom-hi', 'tom-lo', 'tom-lo'))
    plan.append((None, 20, swell(1.2), 0.4, 0.0, 0))
    # Chorus (bars 6-12): the sad hook sings over half-time weight.
    chorus_chords = ((6, DM, 1.6), (7, DM, 0.9), (8, BB, 0.9), (9, C, 0.9), (10, DM, 0.9), (11, BB, 0.9), (12, C, 1.2))
    for bar, c, decay in chorus_chords:
        wide(plan, gtr, r, 4 * bar, c[1], 0.4, 0.0, decay)
        chugs(plan, gtr, r, bar, c[0], loud=0.3)
        bass_bar(plan, gtr, r, bar, c[2], 0.45, pattern=((0, 2), (2.5, 1)))
        drums(plan, r, bar, [(0, 1.0), (2.5, 0.8)], [(2, 0.9)], hats='hat-soft', hg=0.14)
    for b, n, beats in ((24, 74, 1), (25, 77, 1), (26, 76, 1.5), (27.5, 74, .5), (28, 72, 1), (29, 74, 1), (30, 70, 2),
                        (32, 70, 1), (33, 74, 1), (34, 77, 1.5), (35.5, 74, .5),
                        (36, 76, 1.5), (37.5, 72, 1), (38.5, 74, .5),
                        (40, 74, 1), (41, 77, 1), (42, 76, 1.5), (43.5, 74, .5),
                        (44, 77, 2), (46, 76, 2),
                        (48, 76, 1.5), (49.5, 74, 1), (50.5, 72, 1), (51.5, 74, .5)):
        plan.append(lead(gtr, b, n, beats, spb, 0.32, 0.1, r))
    for b, n in ((30, 70), (44, 77), (46, 76)):
        plan.append((horn, b, n, 0.24, -0.1, 2400))
    plan.append((None, 24, drum('crash', r), 0.45, 0.1, 0))
    fill(plan, r, 30.5, ('tom-hi', 'tom-hi', 'tom-lo', 'tom-lo'), step=0.35)
    # Outro (bar 13): one last statement, then the roll into the seam.
    wide(plan, gtr, r, 52, DM[1], 0.48, 0.0, 2.6)
    plan.append(lead(gtr, 52, 74, 1.5, spb, 0.3, 0.1, r))
    plan.append(lead(gtr, 53.5, 77, 1, spb, 0.3, 0.1, r))
    plan.append(lead(gtr, 54.5, 74, 1.5, spb, 0.3, 0.1, r))
    bass_bar(plan, gtr, r, 13, 26, 0.46, pattern=((0, 2), (2.5, 1)))
    drums(plan, r, 13, [(0, 0.9)], [(2, 0.6)])
    plan.append((None, 52, drum('crash', r), 0.5, 0.1, 0))
    plan.append((None, 52, swell(2.4), 0.5, 0.0, 0))
    return perform(14, 90, 0.15, 1.2, plan, seed)


def dungeon_doom(seed):
    """80 bpm, 14 bars, D minor phrygian. Aggressive: an oppressive chug verse,
    a snare build, then a chorus of punchy riffs and double-kick bursts over
    chords that darken to Eb, ending on one big chord and a roll."""
    horn, gtr, r = vsco('horn'), guitar(), rng(seed, 11)
    spb = 60 / 80
    DM, EB, C = (38, [38, 45, 50], 26), (39, [39, 46, 51], 39), (36, [36, 43, 48], 36)
    plan = []
    # Verse (bars 0-3): oppressive — heavy chugs, pushy kick, low horns.
    for b, c in enumerate((DM, DM, EB, DM)):
        chugs(plan, gtr, r, b, c[0], loud=0.3)
        bass_bar(plan, gtr, r, b, c[2], 0.45)
        drums(plan, r, b, [(0, 1.0), (0.75, 0.7), (2.5, 0.9)], [(2, 0.8)], hats='hat-soft', hg=0.14)
        plan.append((horn, 4 * b, {38: 50, 39: 51}[c[0]], 0.24, 0.0, 1600))
    # Pre-chorus (bars 4-5): the snare builds 16ths into the drop.
    for b, c in ((4, DM), (5, EB)):
        chugs(plan, gtr, r, b, c[0], loud=0.32)
        bass_bar(plan, gtr, r, b, c[2], 0.46)
        drums(plan, r, b, [(0, 1.0), (0.75, 0.7), (2.5, 0.9)], [(2, 0.85)], hats='hat-soft', hg=0.15)
    for k in range(8):
        plan.append((None, 22 + k * 0.25, drum('snare', r), 0.3 + 0.06 * k, 0.05, 0))
    plan.append((None, 23, drum('tom-hi', r), 0.6, 0.0, 0))
    plan.append((None, 23.5, drum('tom-lo', r), 0.7, 0.0, 0))
    plan.append((None, 21, swell(1.6), 0.45, 0.0, 0))
    # Chorus (bars 6-11): punchy riffs, chords darkening to Eb, kick bursts.
    chorus = ((6, DM, 1.4), (7, DM, 0.9), (8, EB, 1.4), (9, EB, 0.9), (10, DM, 1.0), (11, C, 1.0))
    for bar, c, decay in chorus:
        wide(plan, gtr, r, 4 * bar, c[1], 0.42, 0.0, decay)
        chugs(plan, gtr, r, bar, c[0], loud=0.34)
        bass_bar(plan, gtr, r, bar, c[2], 0.48)
        if bar in (6, 8, 10):  # double-kick burst on the darker bars' heads
            for k, g in enumerate((0.9, 0.75, 0.6, 0.5)):
                plan.append((None, 4 * bar + k * 0.25, drum('kick', r), g, 0.0, 0))
            drums(plan, r, bar, [(2.5, 0.9)], [(2, 0.9)], hats='hat-soft', hg=0.16)
        else:
            drums(plan, r, bar, [(0, 1.0), (0.75, 0.7), (2.5, 0.9)], [(2, 0.9)], hats='hat-soft', hg=0.16)
    for b, n, beats in ((24, 74, .5), (24.5, 74, .5), (25, 75, .5), (25.5, 74, .5), (26, 72, .5), (26.5, 74, .5), (27, 77, 1),
                        (28, 74, .5), (28.5, 74, .5), (29, 75, .5), (29.5, 74, .5), (30, 70, .5), (30.5, 72, .5), (31, 74, 1),
                        (32, 75, .5), (32.5, 75, .5), (33, 74, .5), (33.5, 75, .5), (34, 79, .5), (34.5, 75, .5), (35, 74, 1),
                        (36, 75, .5), (36.5, 75, .5), (37, 74, .5), (37.5, 75, .5), (38, 79, 2),
                        (40, 74, .5), (40.5, 74, .5), (41, 75, .5), (41.5, 74, .5), (42, 72, .5), (42.5, 74, .5), (43, 77, 1),
                        (44, 72, .5), (44.5, 74, .5), (45, 76, .5), (45.5, 74, .5), (46, 72, 1), (47, 71, 1)):
        plan.append(lead(gtr, b, n, beats, spb, 0.34, 0.1, r))
    for b in (24, 32, 40):
        plan.append((None, b, drum('crash', r), 0.5, 0.1, 0))
    fill(plan, r, 46.5, ('tom-hi', 'tom-hi', 'tom-lo', 'tom-lo'), step=0.3)
    # Outro: a quiet bar, then the big chord and the roll into the seam.
    chugs(plan, gtr, r, 12, DM[0], loud=0.22)
    bass_bar(plan, gtr, r, 12, 26, 0.42, pattern=((0, 2), (2.5, 1)))
    drums(plan, r, 12, [(0, 0.7)], [(2, 0.5)])
    plan.append((horn, 48, 50, 0.26, 0.0, 1800))
    wide(plan, gtr, r, 52, DM[1], 0.5, 0.0, 3.0)
    plan.append(lead(gtr, 52, 74, 2, spb, 0.32, 0.1, r))
    plan.append(lead(gtr, 54, 77, 2, spb, 0.32, 0.1, r))
    bass_bar(plan, gtr, r, 13, 26, 0.48, pattern=((0, 2), (2.5, 1)))
    drums(plan, r, 13, [(0, 1.0), (2, 0.9)], [])
    for k in range(5):
        plan.append((None, 54.75 + k * 0.25, drum('snare', r), 0.4 + 0.12 * k, 0.05, 0))
    plan.append((horn, 52, 50, 0.3, 0.0, 1800))
    plan.append((None, 52, drum('crash', r), 0.55, 0.1, 0))
    plan.append((None, 51, swell(2.6), 0.52, 0.0, 0))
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
           'MY CALL, arena, rock: verse to explosive chorus, the lead sings the hook'),
    Recipe('arena-anthem', 'music', 'music', 1, True, arena_anthem,
           'MY CALL, arena, rock: symphonic half-time, horn and lead cry in unison'),
    Recipe('dungeon-rock', 'music', 'music', 1, True, dungeon_rock,
           'MY CALL, dungeon, rock: dark verse, a melancholic lead over the chorus'),
    Recipe('dungeon-doom', 'music', 'music', 1, True, dungeon_doom,
           'MY CALL, dungeon, rock: aggressive riffing, kick bursts, a big ending'),
]

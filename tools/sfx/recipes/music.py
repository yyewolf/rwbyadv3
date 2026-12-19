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
import re

from . import rig
from .kit import SR, Mix, Recipe, drum, guitar, load, lowpass, np, rng, src_dir, vsco

ROLLS = os.path.join(src_dir(), 'vsco', 'Percussion', 'Timpani', 'Rolls')


def perform(bars, bpm, wet, decay, plan, seed, wrap=False):
    """Turns a note plan into one seamless loop period.

    Plan entries are (instrument, beat, midi, gain, pan, lowpass) for notes —
    lowpass in Hz, or 0 for none — (None, beat, clip, gain, pan, 0) for
    ready-made clips such as timpani swells, and ('guitar', beat, Strike,
    gain, pan, 0) for the electric guitar parts, which rig.play() performs
    and amplifies as whole takes, each exactly one period long.

    Written notes outside a bank are skipped, never fatal; their count is
    left in perform.dropped so renders can be checked for it.

    wrap: a note humanized to just before beat 0 is laid at the end of the
    period instead of clamped to its start, so a downbeat hit is whole on
    both sides of the seam (the rock songs; the string loops keep the old
    placement so they render unchanged).
    """
    spb = 60.0 / bpm
    period = bars * 4 * spb
    r = rng(seed, 11)
    laid, strikes, dropped = [], [], 0
    for inst, beat, what, gain, pan, lp in plan:
        if inst == 'guitar':
            strikes.append((beat, what, gain, pan))
            continue
        x = what if inst is None else inst.note(what, r.uniform(0.82, 1.06), r)
        if x is None:  # a written note outside the bank: skip, never fail
            dropped += 1
            continue
        if lp:
            x = lowpass(x, lp)
        # One shared humanized performance: both periods get the same timing,
        # velocity and sample, which is what makes the cut period periodic.
        t = beat * spb + r.normal(0.0, 0.01)
        laid.append((x, t % period if wrap else t, gain, pan))
    m = Mix(period * 2 + 1.5, seed)
    for x, t, gain, pan in laid:
        m.add(x, t, gain, pan)
        m.add(x, t + period, gain, pan)
    if strikes:
        # Guitar takes are already circular: one copy per period, placed on
        # the exact sample the kept period starts at (Mix.add truncates its
        # time to a sample, which can land one early and click at the seam).
        takes, lost = rig.play(strikes, bpm, period, seed)
        dropped += lost
        p = int(round(period * SR))
        for x, pan in takes:
            gl, gr = np.cos((pan + 1) * np.pi / 4) * 1.414, np.sin((pan + 1) * np.pi / 4) * 1.414
            for i in (0, p):
                m.buf[i:i + p, 0] += x[:p, 0] * gl
                m.buf[i:i + p, 1] += x[:p, 1] * gr
    perform.dropped = dropped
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
# The owner's note after hearing the string loops: RWBY leans rock. These are
# songs for a band: a real drum kit, two rhythm guitars, a bass, a lead and a
# harmony lead (rig.py), with the orchestral palette only as colour (harp,
# pizzicato, timpani). No horns: the owner does not want them in the rock.
#
# Every song is written on a Chart: named sections of bars with their chords.
# Parts are placed relative to their section's first beat, never at
# hand-computed absolute beats, and audit() checks the finished plan against
# the chart: every event inside the loop, long melody notes on chord tones,
# bass and power chords on the chord, twin leads never a second apart. That
# is the class of bug where a chorus hook written at 8 * bar wrapped round
# the loop and sang the chorus over the verse's chords.

PC = {'C': 0, 'C#': 1, 'Db': 1, 'D': 2, 'D#': 3, 'Eb': 3, 'E': 4, 'F': 5, 'F#': 6,
      'G': 7, 'G#': 8, 'Ab': 8, 'A': 9, 'A#': 10, 'Bb': 10, 'B': 11}
A_MINOR = {9, 11, 0, 2, 4, 5, 7}
E_MINOR = {4, 6, 7, 9, 11, 0, 2}
D_MINOR = {2, 4, 5, 7, 9, 10, 0}
D_PHRYGIAN = {2, 3, 5, 7, 9, 10, 0}


def chord_tones(name):
    """(root pitch class, chord pitch classes) of a chord name: 'Am', 'F',
    'B7', or 'D5' for a bare power chord."""
    m = re.fullmatch(r'([A-G][b#]?)(m|5|7)?', name)
    root, q = PC[m.group(1)], m.group(2) or ''
    pcs = {root, (root + 7) % 12}
    if q == 'm':
        pcs.add((root + 3) % 12)
    elif q in ('', '7'):
        pcs.add((root + 4) % 12)
    if q == '7':
        pcs.add((root + 10) % 12)
    return root, pcs


def colours(name):
    """Pitch classes a held melody note may sit on over this chord: its tones,
    the 9th and the flat 7th; the 6th and major 7th over a major chord; the
    4th and minor 3rd over a bare power chord."""
    root, pcs = chord_tones(name)
    ok = pcs | {(root + 2) % 12, (root + 10) % 12}
    if (root + 4) % 12 in pcs:
        ok |= {(root + 9) % 12, (root + 11) % 12}
    if len(pcs) == 2:
        ok |= {(root + 3) % 12, (root + 5) % 12}
    return ok


def low(name):
    """The chord's root on the low strings, C2..B2: where chugs and power chords live."""
    return 36 + chord_tones(name)[0]


def power(name, octave=True):
    n = low(name)
    return (n, n + 7, n + 12) if octave else (n, n + 7)


class Section:
    def __init__(self, name, start, chords):
        self.name, self.start, self.chords = name, start, chords
        self.beat = 4 * start

    def __len__(self):
        return len(self.chords)

    def bars(self):
        """(index in the section, absolute bar, chord on the bar's downbeat)."""
        for i, c in enumerate(self.chords):
            yield i, self.start + i, (c[0] if isinstance(c, tuple) else c)


class Chart:
    """A song's map: sections of bars, one chord per bar or a tuple of chords
    splitting the bar evenly."""

    def __init__(self, bpm):
        self.bpm, self.spb, self.bars, self.spans, self.sections = bpm, 60.0 / bpm, 0, [], []

    def section(self, name, chords):
        start = self.bars
        for i, c in enumerate(chords):
            parts = c if isinstance(c, tuple) else (c,)
            for k, nm in enumerate(parts):
                b0 = 4 * (start + i) + 4 * k / len(parts)
                self.spans.append((b0, b0 + 4 / len(parts), nm))
        self.bars += len(chords)
        self.sections.append(Section(name, start, list(chords)))
        return self.sections[-1]

    def at(self, beat):
        beat %= 4 * self.bars
        for b0, b1, nm in self.spans:
            if b0 <= beat < b1:
                return nm

    def form(self):
        return ' → '.join(f'{s.name} {len(s)}' for s in self.sections)


def audit(plan, chart):
    """What in the plan disagrees with the chart, as readable lines."""
    issues, end = [], 4 * chart.bars
    spans = chart.spans + [(b0 + end, b1 + end, nm) for b0, b1, nm in chart.spans]
    leads = {}
    for inst, beat, what, _g, _p, _lp in plan:
        if not 0 <= beat < end:
            issues.append(f'event at beat {beat} is outside the loop (0..{end})')
            continue
        if inst != 'guitar':
            continue
        s, here = what, chart.at(beat)
        if s.part in ('lead', 'lead2'):
            n = s.notes[0]
            leads.setdefault(round(beat * 4) / 4, {})[s.part] = n
            for b0, b1, nm in spans:
                if min(b1, beat + s.beats) - max(b0, beat) >= 1.0 and n % 12 not in colours(nm):
                    issues.append(f'{s.part} {n} held at beat {beat} over {nm}')
        elif s.part == 'clean' and s.notes[0] % 12 not in colours(here):
            issues.append(f'clean {s.notes[0]} at beat {beat} over {here}')
        elif s.part in ('chord', 'bass') and not (s.part == 'bass' and s.take) \
                and s.notes[0] % 12 not in chord_tones(here)[1]:
            issues.append(f'{s.part} {s.notes[0]} at beat {beat} over {here}')
    for beat, pair in leads.items():
        if len(pair) == 2 and abs(pair['lead'] - pair['lead2']) % 12 in (1, 2, 6, 11):
            issues.append(f'twin leads {pair["lead"]}/{pair["lead2"]} clash at beat {beat}')
    return issues


def chug(inst, beat, n, gain, pan, r, fifth=False, open=False, octave=False):
    """A rhythm stroke for the two rhythm players (rig.py doubles every one,
    hard left and right): palm muted on the root (and its fifth when the part
    digs in), or open — a riff accent ringing until the next stroke."""
    notes = (n, n + 7, n + 12) if octave else ((n, n + 7) if fifth or open else (n,))
    return ('guitar', beat, rig.Strike(inst, 'chug', notes, open=open), gain, pan, 0)


def chord(inst, beat, notes, gain, pan, decay, r, take=0):
    """A power chord, strummed low to high and let ring for about `decay`
    seconds before the hand mutes it; `take` names which of the two rhythm
    players strums it."""
    return [('guitar', beat, rig.Strike(inst, 'chord', tuple(notes), ring=decay, take=take), gain, pan, 0)]


def bass(inst, beat, n, gain, pan, r, beats=0.0, riff=False):
    """The bass voice: the guitar DI an octave down, barely driven, held for
    `beats` (0: until the next note). A bass doubling a riff (riff=True,
    marked as take 1 for audit()) is free to leave the chord."""
    return ('guitar', beat, rig.Strike(inst, 'bass', (n,), beats=beats, take=int(riff)), gain, pan, 0)


def sing(plan, inst, beat, phrase, gain, part='lead', pan=0.14):
    """A melody for a lead player: [(offset, midi, beats)] from `beat`.
    rig.py plays it as one string: picks, hammer ons, slides, bends and
    vibrato are the player's choices."""
    for off, n, beats in phrase:
        plan.append(('guitar', beat + off, rig.Strike(inst, part, (n,), beats=beats), gain, pan, 0))


def harmony(chart, beat, phrase, scale):
    """The twin lead's line under a melody: on chord tones, the nearest note
    a third below (else a sixth, else a fourth) that is a chord tone of every
    chord the note is held over; passing notes take the diatonic third below
    in the song's scale, so the pair stays in key and in the chord."""
    out = []
    for off, n, beats in phrase:
        t = beat + off
        held = [chart.at(t + k) for k in np.arange(0.0, max(beats - 0.5, 0.0) + 1e-9, 1.0)]
        need = set.intersection(*(chord_tones(c)[1] for c in held))
        h = None
        if n % 12 in chord_tones(chart.at(t))[1] and beats >= 0.5:
            h = next((n - gap for gap in (3, 4, 8, 9, 5) if (n - gap) % 12 in need), None)
        if h is None:
            h = next((n - gap for gap in (3, 4) if (n - gap) % 12 in scale), n - 3)
        out.append((off, h, beats))
    return out


def riff(plan, inst, r, beat, cells, gain, bass_gain=0.0, kick=0.0):
    """A riff for the rhythm players: (offset, midi, 'm' muted | 'M' muted with
    the fifth | 'o' open power chord). The bass doubles it an octave down and
    the kick can lock to its open accents, the way a band plays a riff."""
    for k, (off, n, kind) in enumerate(cells):
        accent = 1.08 if kind == 'o' else 1.0
        plan.append(chug(inst, beat + off, n, gain * accent * float(r.uniform(0.93, 1.07)), 0.0, r,
                         fifth=kind == 'M', open=kind == 'o'))
        nxt = cells[k + 1][0] if k + 1 < len(cells) else 4.0
        if bass_gain:
            plan.append(bass(inst, beat + off, n - 12, bass_gain, 0.0, r, beats=min(nxt - off, 1.0) * 0.9, riff=True))
        if kick and kind == 'o':
            plan.append((None, beat + off, drum('kick', r), kick * float(r.uniform(0.93, 1.05)), 0.0, 0))


def chugs(plan, inst, r, bar, n, loud=0.3, step=0.5, fifth=None, upto=4.0):
    """The chug engine on an even grid (8ths, or 16ths at step 0.25) up to
    beat `upto` of the bar, accents on the counts, every gain jittered — the
    grid should feel pushed, not sequenced."""
    for k in range(int(round(upto / step))):
        off = k * step
        g = loud + 0.06 if k == 0 else (loud if off % 1 == 0 else loud * 0.83)
        plan.append(chug(inst, 4 * bar + off, n, g * float(r.uniform(0.92, 1.08)), 0.0, r,
                         fifth=(loud >= 0.3) if fifth is None else fifth))


def gallop(plan, inst, r, bar, n, loud=0.3):
    """The gallop: an 8th and two 16ths on every beat, the first one accented."""
    for k in range(4):
        for off, acc in ((0, 1.1), (0.5, 0.85), (0.75, 0.9)):
            plan.append(chug(inst, 4 * bar + k + off, n, loud * acc * float(r.uniform(0.93, 1.07)), 0.0, r,
                             fifth=True))


def bass_bar(plan, inst, r, bar, n, gain, pattern=((0, 1), (1.5, 0.5), (2.5, 1), (3.5, 0.5))):
    for off, beats in pattern:
        plan.append(bass(inst, 4 * bar + off, n, gain, 0.0, r, beats))


EIGHTHS = tuple((k * 0.5, 0.45) for k in range(8))


def fill(plan, r, beat, kinds, step=0.25, g0=0.45, g1=0.85):
    """A rising drum fill into a section change."""
    for i, kind in enumerate(kinds):
        g = g0 + (g1 - g0) * i / max(len(kinds) - 1, 1)
        plan.append((None, beat + i * step, drum(kind, r), g, 0.0, 0))


def hit(plan, r, beat, kind, gain, pan=0.0):
    plan.append((None, beat, drum(kind, r), gain * float(r.uniform(0.93, 1.07)), pan, 0))


def groove(plan, r, bar, style, g=1.0):
    """One bar of the kit in a named feel, scaled by g:
    pulse (kick and a side stick: barely there), tight (verse restraint),
    rock (backbeat), four (kick on every beat), drive (chorus on the ride),
    half (half time, snare on 3), double (double time: kick on the beats,
    snare on every off beat), blast (double bass 16ths under the off-beat
    snare), heavy (half-time snare, quarter hats; the riff adds the kick),
    toms (a floor-tom pulse)."""
    b = 4 * bar

    def h(kind, off, v, pan=0.0):
        hit(plan, r, b + off, kind, v * g, pan)
    if style == 'pulse':
        h('kick', 0, 0.6)
        h('rim', 2, 0.4, 0.05)
    elif style == 'tight':
        h('kick', 0, 0.7)
        h('kick', 2.5, 0.5)
        h('rim', 1, 0.45, 0.05)
        h('rim', 3, 0.45, 0.05)
        for k in range(8):
            h('hat-soft', k * 0.5, 0.12 if k % 2 == 0 else 0.08, -0.15)
    elif style == 'rock':
        for off, v in ((0, 0.85), (2, 0.75), (2.5, 0.6)):
            h('kick', off, v)
        for off in (1, 3):
            h('snare', off, 0.75, 0.05)
        for k in range(8):
            h('hat', k * 0.5, 0.2 if k % 2 == 0 else 0.13, -0.15)
    elif style == 'four':
        for k in range(4):
            h('kick', k, 0.8)
        for off in (1, 3):
            h('snare', off, 0.75, 0.05)
        for k in range(8):
            h('hat', k * 0.5, 0.2 if k % 2 == 0 else 0.14, -0.15)
    elif style == 'drive':
        for off, v in ((0, 0.95), (1.5, 0.65), (2, 0.85), (2.5, 0.7)):
            h('kick', off, v)
        for off in (1, 3):
            h('snare', off, 0.9, 0.05)
        for k in range(8):
            h('ride', k * 0.5, 0.2 if k % 2 == 0 else 0.14, 0.2)
    elif style == 'half':
        for off, v in ((0, 1.0), (1.5, 0.55), (2.5, 0.8), (3.5, 0.5)):
            h('kick', off, v)
        h('snare', 2, 0.95, 0.05)
        for k in range(4):
            h('ride', k, 0.22, 0.2)
    elif style == 'double':
        for k in range(4):
            h('kick', k, 0.85)
            h('snare', k + 0.5, 0.72, 0.05)
            h('hat', k, 0.2, -0.15)
            h('hat', k + 0.5, 0.13, -0.15)
    elif style == 'blast':
        for k in range(16):
            h('kick', k * 0.25, 0.75 if k % 4 == 0 else 0.48)
        for k in range(4):
            h('snare', k + 0.5, 0.75, 0.05)
            h('ride', k, 0.2, 0.2)
    elif style == 'heavy':
        h('snare', 2, 0.9, 0.05)
        for k in range(4):
            h('hat', k, 0.16, -0.15)
    elif style == 'toms':
        h('kick', 0, 0.6)
        for k in range(4):
            h('tom-floor', k, 0.42 if k % 2 == 0 else 0.3, -0.1)


def swell_into(plan, beat, seconds, spb, gain=0.45, which=0):
    """A timpani roll that peaks exactly on `beat`."""
    plan.append((None, beat - seconds / spb, swell(seconds, which), gain, 0.0, 0))


def arp(harp, beat, notes, gain, pan, lp):
    """A harp arpeggio, one note per 8th: the delicate counter-voice of a verse."""
    return [(harp, beat + i * 0.5, n, gain, pan, lp) for i, n in enumerate(notes)]


def picked(plan, inst, beat, notes, gain, ring, step=0.5, pan=-0.3):
    """A clean let-ring arpeggio, one string per note."""
    for i, n in enumerate(notes):
        plan.append(('guitar', beat + i * step, rig.Strike(inst, 'clean', (n,), ring=ring), gain, pan, 0))


def wide(plan, inst, r, beat, notes, gain, pan, decay):
    """A doubled power chord: two players, each their own take, panned wide
    by rig.py; the second is a hair late, as no two players are locked."""
    plan += chord(inst, beat, notes, gain, pan, decay, r, take=0)
    plan += chord(inst, beat + 0.02, notes, gain * 0.92, pan, decay, r, take=1)


def song(chart, wet, decay, plan, seed):
    """Render a chart's plan, after checking it against the chart."""
    perform.issues = audit(plan, chart)
    perform.form = chart.form()
    return perform(chart.bars, chart.bpm, wet, decay, plan, seed, wrap=True)


# ------------------------------------------------------------------ arena ---

def arena_rock(seed):
    """140 bpm, A minor. Driving and rebellious.

    verse 8 → pre-chorus 4 → chorus 8 → bridge 4 → double time 4 → final
    chorus 8, then the fill turns it back into the verse.

    The signature is a shout: E E G A —, three 8ths climbing into a held root
    (5 5 b7 1). The verse riff (A A C A D A C A, its answer snarling on the
    blue note) carries the verse while the lead teases the shout low, then an
    octave up. The pre-chorus climbs A B C E in long notes over F G F E and
    stops dead on the E chord. The chorus is the shout as a hook, four
    two-bar phrases over Am F C G; the last one leaps to a high C. The bridge
    drops to a clean guitar and floor toms with the shout slowed down in D
    minor; double time then sequences it up bar by bar (E E G A, G G A C,
    A A C D, E E G# B) straight into the final chorus, twin-harmonised."""
    gtr, r = guitar(), rng(seed, 11)
    ch = Chart(140)
    verse = ch.section('verse', ['Am'] * 7 + [('Am', 'Am', 'F', 'G')])
    pre = ch.section('pre-chorus', ['F', 'G', 'F', 'E'])
    chorus = ch.section('chorus', ['Am', 'F', 'C', 'G'] * 2)
    bridge = ch.section('bridge', ['Dm', 'F', 'Dm', 'E'])
    double = ch.section('double time', ['Am', 'C', 'D5', 'E'])
    final = ch.section('final chorus', ['Am', 'F', 'C', 'G'] * 2)
    spb = ch.spb
    plan = []

    # The riff, and its answers: one snarls on the blue note, one pushes to F G.
    RA = [(0, 45, 'm'), (.5, 45, 'm'), (1, 48, 'o'), (1.5, 45, 'm'), (2, 50, 'o'), (2.5, 45, 'm'), (3, 48, 'o'), (3.5, 45, 'm')]
    RB = [(0, 45, 'm'), (.5, 45, 'm'), (1, 48, 'o'), (1.5, 45, 'm'), (2, 50, 'o'), (2.5, 51, 'o'), (3, 50, 'o'), (3.5, 43, 'o')]
    RC = [(0, 45, 'm'), (.5, 45, 'm'), (1, 48, 'o'), (1.5, 45, 'm'), (2, 41, 'o'), (2.5, 41, 'm'), (3, 43, 'o'), (3.5, 43, 'm')]
    SHOUT = [(0, 64, .5), (.5, 64, .5), (1, 67, .5), (1.5, 69, 2.5)]
    # Verse: four bars of riff on a side stick, then the backbeat lands; the
    # lead answers the riff with the shout, low, then an octave up.
    for i, bar, _ in verse.bars():
        cells = RC if i == 7 else (RB if i % 2 else RA)
        riff(plan, gtr, r, 4 * bar, cells, 0.2 if i < 4 else 0.26, bass_gain=0.0 if i < 2 else 0.4)
        groove(plan, r, bar, 'tight' if i < 4 else 'rock', 0.9)
    sing(plan, gtr, verse.beat + 6, SHOUT, 0.24)
    sing(plan, gtr, verse.beat + 14, SHOUT, 0.26)
    sing(plan, gtr, verse.beat + 22, [(o, n + 12, b) for o, n, b in SHOUT], 0.3)
    fill(plan, r, verse.beat + 31, ('snare', 'snare', 'tom-hi', 'tom-lo'))

    # Pre-chorus: every 8th accented, rising; the lead climbs A B C E; the
    # E chord hits and everything stops but a snare roll and the timpani.
    for i, bar, c in pre.bars():
        if i < 3:
            chugs(plan, gtr, r, bar, low(c), loud=0.25 + 0.03 * i, fifth=True)
            bass_bar(plan, gtr, r, bar, low(c) - 12, 0.44, EIGHTHS)
            groove(plan, r, bar, 'four', 0.9 + 0.05 * i)
            if i == 2:
                for k in range(8):
                    hit(plan, r, 4 * bar + k * 0.5, 'snare', 0.3 + 0.04 * k, 0.05)
        else:
            wide(plan, gtr, r, 4 * bar, power(c), 0.42, 0.0, 0.9)
            plan.append(bass(gtr, 4 * bar, low(c) - 12, 0.46, 0.0, r, beats=1.5))
            hit(plan, r, 4 * bar, 'kick', 0.95)
            hit(plan, r, 4 * bar, 'crash', 0.55, 0.1)
            for k in range(8):
                hit(plan, r, 4 * bar + 2 + k * 0.25, 'snare', 0.3 + 0.07 * k, 0.05)
    sing(plan, gtr, pre.beat, [(0, 69, 4), (4, 71, 4), (8, 72, 4), (12, 76, 3)], 0.27)
    swell_into(plan, chorus.beat, 2.2, spb, 0.45)

    # The hook: the shout as a chorus, four two-bar phrases.
    H1 = [(0, 76, .5), (.5, 76, .5), (1, 79, .5), (1.5, 81, 1.5), (3, 79, .5), (3.5, 76, .5),
          (4, 77, 1.5), (5.5, 76, .5), (6, 72, 2)]
    H2 = [(0, 76, .5), (.5, 76, .5), (1, 79, .5), (1.5, 79, 1.5), (3, 76, .5), (3.5, 74, .5),
          (4, 74, 1.5), (5.5, 71, .5), (6, 74, 2)]
    H3 = [(0, 76, .5), (.5, 76, .5), (1, 79, .5), (1.5, 84, 1.5), (3, 83, .5), (3.5, 81, .5),
          (4, 79, 1.5), (5.5, 81, .5), (6, 83, 2)]

    def full_chorus(sec, last, big):
        for i, bar, c in sec.bars():
            stop = big and i == len(sec) - 1  # the turnaround bar: hit, then the fill
            wide(plan, gtr, r, 4 * bar, power(c), 0.42 if big else 0.38, 0.0, 0.9 if stop else 1.1)
            chugs(plan, gtr, r, bar, low(c), loud=0.33 if big else 0.3, upto=2.0 if stop else 4.0)
            bass_bar(plan, gtr, r, bar, low(c) - 12, 0.46, EIGHTHS[:4] if stop else EIGHTHS)
            if stop:
                hit(plan, r, 4 * bar, 'kick', 1.0)
                hit(plan, r, 4 * bar + 1, 'snare', 0.9, 0.05)
                hit(plan, r, 4 * bar + 1.5, 'kick', 0.7)
            else:
                groove(plan, r, bar, 'drive', 1.05 if big else 1.0)
            if big or i % 2 == 0:
                hit(plan, r, 4 * bar, 'crash', 0.5 if i % 2 == 0 else 0.38, 0.15)
        for k, ph in enumerate((H1, H2, H1, last)):
            sing(plan, gtr, sec.beat + 8 * k, ph, 0.34)
            if big:
                sing(plan, gtr, sec.beat + 8 * k, harmony(ch, sec.beat + 8 * k, ph, A_MINOR), 0.26, 'lead2', -0.2)

    full_chorus(chorus, H2, False)
    fill(plan, r, chorus.beat + 31, ('tom-hi', 'tom-lo', 'tom-floor', 'tom-floor'), g0=0.5, g1=0.75)

    # Bridge: the band drops out. A clean guitar rings, floor toms pulse, and
    # the lead sings the shout slowed down in D minor, rising to the E chord.
    voicing = {'Dm': [50, 57, 62, 65, 69, 65, 62, 57], 'F': [53, 60, 65, 69, 72, 69, 65, 60],
               'E': [52, 59, 64, 68, 71, 68, 64, 59]}
    for i, bar, c in bridge.bars():
        picked(plan, gtr, 4 * bar, voicing[c], 0.3, 1.3)
        plan.append(bass(gtr, 4 * bar, low(c) - 12, 0.38, 0.0, r, beats=3.8))
        if i < 3:
            groove(plan, r, bar, 'toms', 0.9)
        else:
            hit(plan, r, 4 * bar, 'kick', 0.7)
            for k in range(8):
                hit(plan, r, 4 * bar + k * 0.5, 'snare', 0.25 + 0.07 * k, 0.05)
    sing(plan, gtr, bridge.beat, [(0, 69, 1), (1, 69, 1), (2, 72, 1), (3, 74, 3), (6, 72, 1), (7, 69, 1),
                                  (8, 69, 1), (9, 69, 1), (10, 72, 1), (11, 76, 3), (14, 80, 2)], 0.26)
    swell_into(plan, double.beat, 1.6, spb, 0.4, 1)

    # Double time: 16th chugs, kick on the beats and snare on every off-beat;
    # the twin leads sequence the shout up a step each bar into the chorus.
    for i, bar, c in double.bars():
        wide(plan, gtr, r, 4 * bar, power(c), 0.36, 0.0, 0.6)
        chugs(plan, gtr, r, bar, low(c), loud=0.27, step=0.25, fifth=True)
        bass_bar(plan, gtr, r, bar, low(c) - 12, 0.46, EIGHTHS)
        groove(plan, r, bar, 'double', 1.0)
        hit(plan, r, 4 * bar, 'crash', 0.45, -0.15)
    climb = [(4 * k + o, n, .5) for k, cell in enumerate(([76, 76, 79, 81], [79, 79, 81, 84], [81, 81, 84, 86]))
             for o, n in zip((0, .5, 1, 1.5, 2, 2.5, 3, 3.5), cell * 2)]
    climb += [(12, 76, .5), (12.5, 76, .5), (13, 80, .5), (13.5, 83, 2.5)]
    sing(plan, gtr, double.beat, climb, 0.32)
    sing(plan, gtr, double.beat, harmony(ch, double.beat, climb, A_MINOR), 0.24, 'lead2', -0.2)
    fill(plan, r, double.beat + 15, ('snare', 'snare', 'tom-hi', 'tom-lo'), g0=0.6, g1=0.95)

    # Final chorus: twin-harmonised, a crash on every bar, the high C, then
    # the turnaround: the G chord hits and the fill hands back to the verse.
    full_chorus(final, H3, True)
    fill(plan, r, final.beat + 30, ('snare', 'snare', 'tom-hi', 'tom-hi', 'tom-lo', 'tom-lo', 'tom-floor', 'tom-floor'),
         g0=0.5, g1=0.9)
    return song(ch, 0.1, 0.9, plan, seed)


def arena_anthem(seed):
    """126 bpm, E minor. Elegant symphonic power, horn free: the guitars are
    the orchestra.

    verse 8 → pre-chorus 4 → chorus 8 → bridge 4 → gallop 4 → final chorus 8,
    then the B chord resolves into the verse.

    The signature is a heroic rise: B . E — F# G, a fourth up, then two steps
    climbing to a held note. The verse sings it softly on a clean guitar over
    harp arpeggios and plucked cello (Em C Am B), and pizzicato violins join
    halfway. The pre-chorus swells with wide chords and rising 8ths and
    stops on the B chord. The chorus is half time: the lead plays the rise
    from B, answers it from D, plays it again from B, then climbs to its peak
    from E (to a high C over Am) and falls through the leading tone
    D# back to E. The bridge goes quiet (harp, floor toms, long lead notes),
    then a double-time gallop plays the rise in 8ths, sequenced up and
    twin-harmonised. The final chorus has twin leads throughout."""
    harp, cello, pizz, gtr, r = vsco('harp'), vsco('cello'), vsco('pizz'), guitar(), rng(seed, 11)
    ch = Chart(126)
    verse = ch.section('verse', ['Em', 'C', 'Am', 'B'] * 2)
    pre = ch.section('pre-chorus', ['C', 'D', 'C', 'B'])
    chorus = ch.section('chorus', ['Em', 'C', 'G', 'D', 'Em', 'C', 'Am', 'B'])
    bridge = ch.section('bridge', ['Am', 'Em', 'C', 'B'])
    gallop_ = ch.section('gallop', ['Em', 'C', 'D', 'B'])
    final = ch.section('final chorus', ['Em', 'C', 'G', 'D', 'Em', 'C', 'Am', 'B'])
    spb = ch.spb
    plan = []
    HARP = {'Em': [52, 59, 64, 67, 71, 67, 64, 59], 'C': [48, 55, 60, 64, 67, 64, 60, 55],
            'Am': [45, 52, 57, 60, 64, 60, 57, 52], 'B': [47, 54, 59, 63, 66, 63, 59, 54]}
    PIZZ = {'Em': [64, 67, 71, 67], 'C': [64, 67, 72, 67], 'Am': [64, 69, 72, 69], 'B': [63, 66, 71, 66],
            'G': [62, 67, 71, 67], 'D': [62, 66, 69, 66]}
    CELLO = {'Em': 40, 'C': 36, 'Am': 45, 'B': 47, 'G': 43, 'D': 38}

    def strings(bar, c, gain):
        """The pizzicato section: violins on 8ths through the chord, cellos on the beats."""
        for k in range(8):
            plan.append((pizz, 4 * bar + k * 0.5, PIZZ[c][k % 4], 2.5 * (gain if k % 2 == 0 else gain * 0.8), 0.3, 0))
        for k in (0, 2):
            plan.append((cello, 4 * bar + k, CELLO[c], gain * 2.6, -0.25, 0))

    # Verse: harp arpeggios and plucked cello; the clean guitar sings the
    # rise and its answer; the pizzicato violins and a soft backbeat join
    # for the second half.
    for i, bar, c in verse.bars():
        plan += arp(harp, 4 * bar, HARP[c], 0.36, -0.2, 2600)
        plan.append((cello, 4 * bar, CELLO[c], 0.4, -0.25, 0))
        if i >= 4:
            plan.append(bass(gtr, 4 * bar, low(c) - 12, 0.38, 0.0, r, beats=3.6))
            for k in range(8):
                plan.append((pizz, 4 * bar + k * 0.5, PIZZ[c][k % 4], 0.3 if k % 2 == 0 else 0.24, 0.3, 0))
        groove(plan, r, bar, 'pulse' if i < 4 else 'tight', 0.9)
    tune = [(0, 59, 1), (1, 64, 1.5), (2.5, 66, .5), (3, 67, 5),
            (8, 64, 1), (9, 69, 1.5), (10.5, 71, .5), (11, 72, 1), (12, 71, 2), (14, 66, 1), (15, 63, 1)]
    for o in (0, 16):
        for off, n, beats in tune:
            plan.append(('guitar', verse.beat + o + off, rig.Strike(gtr, 'clean', (n,), ring=beats * spb + 0.15),
                         0.34, -0.1, 0))
    fill(plan, r, verse.beat + 31, ('tom-hi', 'tom-lo', 'tom-lo', 'tom-floor'), g0=0.35, g1=0.6)

    # Pre-chorus: wide chords ring, the chugs and the strings rise under
    # them; the B chord hits and stops; a snare roll and the timpani lift.
    for i, bar, c in pre.bars():
        if i < 3:
            wide(plan, gtr, r, 4 * bar, power(c), 0.3 + 0.03 * i, 0.0, 1.6)
            chugs(plan, gtr, r, bar, low(c), loud=0.2 + 0.04 * i, fifth=True)
            bass_bar(plan, gtr, r, bar, low(c) - 12, 0.42, EIGHTHS)
            strings(bar, c, 0.15 + 0.02 * i)
            groove(plan, r, bar, 'four', 0.85 + 0.05 * i)
        else:
            wide(plan, gtr, r, 4 * bar, power(c), 0.42, 0.0, 1.0)
            plan.append(bass(gtr, 4 * bar, low(c) - 12, 0.46, 0.0, r, beats=1.5))
            plan.append((cello, 4 * bar, CELLO[c], 0.3, -0.25, 0))
            hit(plan, r, 4 * bar, 'kick', 0.95)
            hit(plan, r, 4 * bar, 'crash', 0.55, 0.1)
            for k in range(8):
                hit(plan, r, 4 * bar + 2 + k * 0.25, 'snare', 0.3 + 0.07 * k, 0.05)
    sing(plan, gtr, pre.beat, [(0, 67, 4), (4, 69, 4), (8, 72, 4), (12, 78, 3)], 0.26)
    swell_into(plan, chorus.beat, 2.4, spb, 0.5)

    # The anthem: the rise from B, its answer from D, the rise again, then
    # the peak from E falling through D# home.
    Q = [(0, 71, 1), (1, 76, 1.5), (2.5, 78, .5), (3, 79, 5)]
    A = [(0, 74, 1), (1, 79, 1.5), (2.5, 81, .5), (3, 83, 3), (6, 81, 1), (7, 78, 1)]
    PEAK = [(0, 76, 1), (1, 81, 1.5), (2.5, 83, .5), (3, 84, 1), (4, 83, 2), (6, 78, 1), (7, 75, 1)]

    def anthem(sec, big):
        for i, bar, c in sec.bars():
            stop = big and i == len(sec) - 1
            for half in ((0,) if stop else (0, 2)):
                wide(plan, gtr, r, 4 * bar + half, power(c), 0.38 if big else 0.36, 0.0, 1.0)
            chugs(plan, gtr, r, bar, low(c), loud=0.28 if big else 0.25, upto=2.0 if stop else 4.0)
            bass_bar(plan, gtr, r, bar, low(c) - 12, 0.46, ((0, 2), (2.5, 1), (3.5, 0.5)))
            strings(bar, c, 0.18 if big else 0.16)
            if stop:
                hit(plan, r, 4 * bar, 'kick', 1.0)
                hit(plan, r, 4 * bar + 1, 'snare', 0.8, 0.05)
            else:
                groove(plan, r, bar, 'half', 1.05 if big else 1.0)
            if big and i % 2 == 0:  # double-kick bursts under the phrase heads
                for k in range(4):
                    hit(plan, r, 4 * bar + k * 0.25, 'kick', 0.8 - 0.08 * k)
            if big or i % 2 == 0:
                hit(plan, r, 4 * bar, 'crash', 0.5 if i % 2 == 0 else 0.36, 0.15)
        for k, ph in enumerate((Q, A, Q, PEAK)):
            sing(plan, gtr, sec.beat + 8 * k, ph, 0.33)
            if big or k == 3:
                sing(plan, gtr, sec.beat + 8 * k, harmony(ch, sec.beat + 8 * k, ph, E_MINOR), 0.25, 'lead2', -0.2)

    anthem(chorus, False)
    fill(plan, r, chorus.beat + 31, ('tom-hi', 'tom-lo', 'tom-floor', 'tom-floor'), g0=0.45, g1=0.7)

    # Bridge: the band falls away to harp, plucked strings and floor toms;
    # the lead holds the rise in long notes, E A | B | C . B | F#.
    for i, bar, c in bridge.bars():
        plan += arp(harp, 4 * bar, HARP[c], 0.34, -0.2, 2600)
        plan.append((cello, 4 * bar, CELLO[c], 0.42, -0.25, 0))
        plan.append((cello, 4 * bar + 2, CELLO[c], 0.34, -0.25, 0))
        plan.append(bass(gtr, 4 * bar, low(c) - 12, 0.38, 0.0, r, beats=3.8))
        if i < 3:
            groove(plan, r, bar, 'toms', 0.85)
        else:
            hit(plan, r, 4 * bar, 'kick', 0.7)
            for k in range(8):
                hit(plan, r, 4 * bar + k * 0.5, 'snare', 0.25 + 0.07 * k, 0.05)
    sing(plan, gtr, bridge.beat, [(0, 76, 2), (2, 81, 2), (4, 83, 4), (8, 84, 3), (11, 83, 1), (12, 78, 4)], 0.24)
    swell_into(plan, gallop_.beat, 1.8, spb, 0.42, 1)

    # Gallop: double time on the kit, the rhythm guitars gallop, and the twin
    # leads play the rise in 8ths, a step higher every bar.
    for i, bar, c in gallop_.bars():
        wide(plan, gtr, r, 4 * bar, power(c), 0.34, 0.0, 0.6)
        gallop(plan, gtr, r, bar, low(c), 0.27)
        bass_bar(plan, gtr, r, bar, low(c) - 12, 0.44, EIGHTHS)
        strings(bar, c, 0.17)
        groove(plan, r, bar, 'double', 1.0)
        hit(plan, r, 4 * bar, 'crash', 0.45, -0.15)
    run_ = [(4 * k + 0.5 * j, n, .5) for k, cell in enumerate(([71, 76, 78, 79, 78, 76, 78, 79],
                                                               [72, 76, 79, 81, 79, 76, 79, 81],
                                                               [74, 78, 81, 83, 81, 78, 81, 83]))
            for j, n in enumerate(cell)]
    run_ += [(12, 75, .5), (12.5, 78, .5), (13, 81, .5), (13.5, 83, 2.5)]
    sing(plan, gtr, gallop_.beat, run_, 0.31)
    sing(plan, gtr, gallop_.beat, harmony(ch, gallop_.beat, run_, E_MINOR), 0.24, 'lead2', -0.2)
    fill(plan, r, gallop_.beat + 15, ('snare', 'snare', 'tom-hi', 'tom-lo'), g0=0.6, g1=0.95)

    # Final chorus, twin leads throughout; the B chord hits, the fill falls
    # away and the D# resolves into the verse's E minor.
    anthem(final, True)
    fill(plan, r, final.beat + 30, ('tom-hi', 'tom-hi', 'tom-lo', 'tom-lo', 'tom-floor', 'tom-floor'),
         step=0.33, g0=0.6, g1=0.4)
    return song(ch, 0.12, 1.0, plan, seed)


# ---------------------------------------------------------------- dungeon ---

def dungeon_rock(seed):
    """90 bpm, D minor. Dark, melancholic alternative rock: quiet verses,
    loud choruses.

    verse 8 → pre-chorus 2 → chorus 8 → bridge 4 → final chorus 4, and the
    A chord turns back into the verse's D minor.

    The signature is a sigh: a minor sixth up, then a half step down (D Bb
    A, or A F E, or C# A G#). The verse is a clean let-ring arpeggio (Dm Bb
    Gm A, then Dm F Gm A); the lead sings the sigh softly over it, first from
    D, then from A. The pre-chorus switches to distortion over Gm and A and
    stops. The chorus lands on Bb instead of D minor, a deceptive cadence, so
    it feels bittersweet: big half-time chords, and the lead sings the sigh
    from D, then from E to a high C, then from D again, then from D with a
    climb to a high C#. The bridge goes quiet (clean guitar, plucked cellos
    playing the sigh, a side stick). The final chorus is the first and last
    phrases with a harmony lead, ending on the A chord that resolves into
    the verse."""
    cello, gtr, r = vsco('cello'), guitar(), rng(seed, 11)
    ch = Chart(90)
    verse = ch.section('verse', ['Dm', 'Bb', 'Gm', 'A', 'Dm', 'F', 'Gm', 'A'])
    pre = ch.section('pre-chorus', ['Gm', 'A'])
    chorus = ch.section('chorus', ['Bb', 'F', 'C', 'Dm', 'Bb', 'F', 'Gm', 'A'])
    bridge = ch.section('bridge', ['Gm', 'Dm', 'Bb', 'A'])
    final = ch.section('final chorus', ['Bb', 'F', 'Gm', 'A'])
    spb = ch.spb
    plan = []
    CLEAN = {'Dm': [50, 57, 64, 65, 69, 65, 64, 57], 'Bb': [46, 53, 60, 62, 65, 62, 60, 53],
             'Gm': [43, 50, 57, 58, 62, 58, 57, 50], 'A': [45, 52, 57, 61, 64, 61, 57, 52],
             'F': [41, 48, 55, 57, 60, 57, 55, 48]}

    # Verse: the clean arpeggio rings; bass from the third bar; the side
    # stick becomes a backbeat halfway; the lead sighs over it.
    for i, bar, c in verse.bars():
        picked(plan, gtr, 4 * bar, CLEAN[c], 0.3, 1.5)
        if i >= 2:
            bass_bar(plan, gtr, r, bar, low(c) - 12, 0.38, ((0, 2), (2, 1.5), (3.5, 0.5)))
        groove(plan, r, bar, 'pulse' if i < 4 else 'tight', 0.9)
    sing(plan, gtr, verse.beat, [(4, 62, 1), (5, 70, 2), (7, 69, 1), (8, 67, 2), (10, 65, 1), (11, 62, 1),
                                 (12, 64, 3), (15, 61, 1),
                                 (20, 69, 1), (21, 77, 2), (23, 76, 1), (24, 74, 2), (26, 70, 1), (27, 67, 1),
                                 (28, 69, 2), (30, 73, 1), (31, 76, 1)], 0.25)

    # Pre-chorus: distortion kicks in; chugs and toms rise; the A chord hits
    # and stops; a roll and the timpani lift into the chorus.
    for i, bar, c in pre.bars():
        if i == 0:
            chugs(plan, gtr, r, bar, low(c), loud=0.24, fifth=True)
            bass_bar(plan, gtr, r, bar, low(c) - 12, 0.44, EIGHTHS)
            for k in range(4):
                hit(plan, r, 4 * bar + k, 'kick', 0.8)
            for k in range(8):
                hit(plan, r, 4 * bar + k * 0.5, 'tom-floor' if k < 4 else 'tom-lo', 0.35 + 0.05 * k)
        else:
            wide(plan, gtr, r, 4 * bar, power(c), 0.4, 0.0, 1.3)
            chugs(plan, gtr, r, bar, low(c), loud=0.3, fifth=True, upto=1.0)
            plan.append(bass(gtr, 4 * bar, low(c) - 12, 0.46, 0.0, r, beats=1.5))
            hit(plan, r, 4 * bar, 'kick', 0.95)
            hit(plan, r, 4 * bar, 'crash', 0.5, 0.1)
            for k in range(8):
                hit(plan, r, 4 * bar + 2 + k * 0.25, 'snare', 0.3 + 0.07 * k, 0.05)
    sing(plan, gtr, pre.beat, [(0, 74, 4), (4, 73, 3)], 0.28)
    swell_into(plan, chorus.beat, 2.2, spb, 0.45)

    # The sighs of the chorus.
    C1 = [(0, 74, 1), (1, 82, 2), (3, 81, 3), (6, 77, 1), (7, 79, 1)]
    C2 = [(0, 76, 1), (1, 84, 2), (3, 82, 1), (4, 81, 4)]
    C3 = [(0, 74, 1), (1, 82, 2), (3, 81, 1), (4, 85, 2), (6, 81, 2)]

    def chorus_(sec, phrases, big):
        for i, bar, c in sec.bars():
            stop = big and i == len(sec) - 1
            wide(plan, gtr, r, 4 * bar, power(c), 0.42 if big else 0.4, 0.0, 1.6 if stop else 2.0)
            if not stop:
                wide(plan, gtr, r, 4 * bar + 2, power(c), 0.32, 0.0, 1.0)
            chugs(plan, gtr, r, bar, low(c), loud=0.31 if big else 0.29, upto=2.0 if stop else 4.0)
            bass_bar(plan, gtr, r, bar, low(c) - 12, 0.46, ((0, 2), (2.5, 1), (3.5, 0.5)))
            if stop:
                hit(plan, r, 4 * bar, 'kick', 1.0)
                hit(plan, r, 4 * bar + 2, 'snare', 0.85, 0.05)
            else:
                groove(plan, r, bar, 'half', 1.05 if big else 1.0)
            if big or i % 4 == 0:
                hit(plan, r, 4 * bar, 'crash', 0.5 if i % 2 == 0 else 0.36, 0.15)
        for k, ph in enumerate(phrases):
            sing(plan, gtr, sec.beat + 8 * k, ph, 0.33)
            if big:
                sing(plan, gtr, sec.beat + 8 * k, harmony(ch, sec.beat + 8 * k, ph, D_MINOR), 0.25, 'lead2', -0.2)

    chorus_(chorus, (C1, C2, C1, C3), False)
    fill(plan, r, chorus.beat + 31, ('tom-hi', 'tom-lo', 'tom-floor', 'tom-floor'), g0=0.5, g1=0.7)

    # Bridge: back to the clean guitar; the cellos pluck the sigh on every
    # chord; the toms and the timpani build in the last bar.
    sighs = {'Gm': (50, 58, 57), 'Dm': (57, 65, 64), 'Bb': (50, 58, 57), 'A': (49, 57, 56)}
    for i, bar, c in bridge.bars():
        picked(plan, gtr, 4 * bar, CLEAN[c], 0.3, 1.5)
        plan.append(bass(gtr, 4 * bar, low(c) - 12, 0.36, 0.0, r, beats=3.8))
        for off, n in zip((0, 1, 3), sighs[c]):
            plan.append((cello, 4 * bar + off, n, 0.7, -0.2, 0))
        if i < 3:
            groove(plan, r, bar, 'pulse', 0.9)
        else:
            for k in range(8):
                hit(plan, r, 4 * bar + k * 0.5, 'tom-floor' if k < 4 else 'tom-lo', 0.3 + 0.06 * k)
            fill(plan, r, 4 * bar + 3, ('snare', 'snare', 'snare', 'snare'), g0=0.5, g1=0.85)
    swell_into(plan, final.beat, 2.4, spb, 0.45, 1)

    # Final chorus: the first and last sighs, harmonised; the A chord rings
    # and the fill turns it into the verse's D minor.
    chorus_(final, (C1, C3), True)
    fill(plan, r, final.beat + 14, ('tom-hi', 'tom-hi', 'tom-lo', 'tom-lo', 'tom-floor', 'tom-floor'),
         step=0.33, g0=0.6, g1=0.4)
    return song(ch, 0.15, 1.2, plan, seed)


def dungeon_doom(seed):
    """80 bpm, D phrygian. Explosive, aggressive metal.

    verse 8 → pre-chorus 2 → chorus 8 (double time) → breakdown 2 → final
    chorus 4 (double time), and the A chord slams back into the riff.

    The signature is the riff: an open D, a gallop of muted 16ths, open Eb,
    F, then a chromatic E Eb D drop; its answer jumps to the tritone, Ab G
    F. The lead's motif is a phrygian wail, A Bb A (a half step up and
    back). The verse is the riff alone with the kick locked to its accents,
    then with a backbeat and the wail answering it. The pre-chorus rings
    Bb, then C and A, under a snare roll, and stops. The chorus is double
    time (double bass 16ths, snare on every off-beat, 16th tremolo chugs):
    the wail is sequenced down through Dm Bb C A, then Eb, peaking on a
    high C# over A. The breakdown halves everything: syncopated open hits
    with space, a china, a chromatic climb to A. The final chorus is twin
    harmonised."""
    gtr, r = guitar(), rng(seed, 11)
    ch = Chart(80)
    verse = ch.section('verse', ['D5'] * 3 + [('D5', 'D5', 'Ab', 'G')] + ['D5'] * 3 + [('D5', 'D5', 'Ab', 'G')])
    pre = ch.section('pre-chorus', ['Bb', ('C', 'A')])
    chorus = ch.section('chorus', ['Dm', 'Bb', 'C', 'A', 'Dm', 'Bb', 'Eb', 'A'])
    breakdown = ch.section('breakdown', ['D5', ('D5', 'D5', 'D5', 'A')])
    final = ch.section('final chorus', ['Dm', 'Bb', 'Eb', 'A'])
    spb = ch.spb
    plan = []
    R1 = [(0, 38, 'o'), (.5, 38, 'm'), (.75, 38, 'm'), (1, 39, 'o'), (1.5, 38, 'm'), (1.75, 38, 'm'),
          (2, 41, 'o'), (2.5, 38, 'm'), (2.75, 38, 'm'), (3, 40, 'o'), (3.25, 39, 'o'), (3.5, 38, 'm'), (3.75, 38, 'm')]
    R2 = [(0, 38, 'o'), (.5, 38, 'm'), (.75, 38, 'm'), (1, 39, 'o'), (1.5, 38, 'm'), (1.75, 38, 'm'),
          (2, 44, 'o'), (2.75, 43, 'o'), (3.5, 41, 'o')]

    # Verse: the riff, the kick locked to its accents; halfway the backbeat
    # and the ride come in and the lead wails back at it.
    for i, bar, _ in verse.bars():
        loud = i >= 4
        riff(plan, gtr, r, 4 * bar, R2 if i % 4 == 3 else R1, 0.32 if loud else 0.27,
             bass_gain=0.42, kick=0.9 if loud else 0.8)
        groove(plan, r, bar, 'heavy', 1.0 if loud else 0.85)
        if loud:
            hit(plan, r, 4 * bar, 'snare' if i % 2 else 'crash', 0.5, 0.1)
    WAIL = [(0, 81, .5), (.5, 82, .5), (1, 81, 2.5)]
    sing(plan, gtr, verse.beat + 16 + 2, WAIL, 0.3)
    sing(plan, gtr, verse.beat + 24 + 2, [(0, 81, .5), (.5, 82, .5), (1, 81, 1), (2, 77, .5), (2.5, 76, 1.5)], 0.31)

    # Pre-chorus: Bb rings under a tremolo that rises; C, then the A chord
    # hits and stops under a snare roll and the timpani.
    for i, bar, c in pre.bars():
        if i == 0:
            wide(plan, gtr, r, 4 * bar, power(c), 0.4, 0.0, 2.6)
            for k in range(16):
                plan.append(chug(gtr, 4 * bar + k * 0.25, low(c), 0.16 + 0.011 * k, 0.0, r, fifth=True))
            plan.append(bass(gtr, 4 * bar, low(c) - 12, 0.44, 0.0, r, beats=3.9))
            for k in range(4):
                hit(plan, r, 4 * bar + k, 'kick', 0.85)
            for k in range(8):
                hit(plan, r, 4 * bar + k * 0.5, 'snare', 0.25 + 0.05 * k, 0.05)
        else:
            wide(plan, gtr, r, 4 * bar, power('C'), 0.42, 0.0, 1.2)
            wide(plan, gtr, r, 4 * bar + 2, power('A'), 0.44, 0.0, 1.3)
            plan.append(bass(gtr, 4 * bar, low('C') - 12, 0.46, 0.0, r, beats=1.9))
            plan.append(bass(gtr, 4 * bar + 2, low('A') - 12, 0.46, 0.0, r, beats=1.5))
            for off in (0, 2):
                hit(plan, r, 4 * bar + off, 'kick', 1.0)
                hit(plan, r, 4 * bar + off, 'china', 0.5, 0.15)
            for k in range(6):
                hit(plan, r, 4 * bar + 2.5 + k * 0.25, 'snare', 0.4 + 0.08 * k, 0.05)
    sing(plan, gtr, pre.beat, [(0, 74, 4), (4, 76, 3.5)], 0.3)
    swell_into(plan, chorus.beat, 2.6, spb, 0.5)

    # The wail, sequenced through the chorus chords.
    K = {'Dm': [(0, 81, .5), (.5, 82, .5), (1, 81, 1.5), (2.5, 77, .5), (3, 76, 1)],
         'Bb': [(0, 77, .5), (.5, 79, .5), (1, 77, 1.5), (2.5, 74, .5), (3, 74, 1)],
         'C': [(0, 79, .5), (.5, 81, .5), (1, 79, 1.5), (2.5, 76, .5), (3, 72, 1)],
         'A': [(0, 76, .5), (.5, 77, .5), (1, 76, 1.5), (2.5, 73, .5), (3, 76, 1)],
         'Eb': [(0, 82, .5), (.5, 84, .5), (1, 82, 1.5), (2.5, 79, .5), (3, 79, 1)]}
    PEAK = [(0, 81, .5), (.5, 82, .5), (1, 81, 1), (2, 85, 2)]

    def blast(sec, big):
        for i, bar, c in sec.bars():
            last = i == len(sec) - 1
            stop = big and last
            wide(plan, gtr, r, 4 * bar, power(c), 0.42, 0.0, 1.8 if stop else 1.0)
            chugs(plan, gtr, r, bar, low(c), loud=0.3 if big else 0.28, step=0.25, fifth=True,
                  upto=2.0 if stop else 4.0)
            bass_bar(plan, gtr, r, bar, low(c) - 12, 0.46, EIGHTHS[:4] if stop else EIGHTHS)
            if stop:
                hit(plan, r, 4 * bar, 'kick', 1.0)
                hit(plan, r, 4 * bar + 0.5, 'snare', 0.85, 0.05)
                hit(plan, r, 4 * bar + 1.5, 'snare', 0.85, 0.05)
            else:
                groove(plan, r, bar, 'blast', 1.05 if big else 1.0)
            hit(plan, r, 4 * bar, 'crash' if i % 2 == 0 else 'china', 0.5, 0.15 if i % 2 == 0 else -0.15)
            ph = PEAK if (last and c == 'A') else K[c]
            sing(plan, gtr, 4 * bar, ph, 0.34)
            if big:
                sing(plan, gtr, 4 * bar, harmony(ch, 4 * bar, ph, D_PHRYGIAN), 0.26, 'lead2', -0.2)

    blast(chorus, False)
    fill(plan, r, chorus.beat + 31, ('snare', 'snare', 'tom-lo', 'tom-floor'), g0=0.7, g1=0.95)

    # Breakdown: half of everything — open hits with air between them, the
    # kick in unison, a china on 1 and 3; the second bar climbs to A.
    BD1 = [(0, 38, 'o'), (.75, 38, 'M'), (1.5, 38, 'o'), (2.5, 38, 'M'), (2.75, 38, 'M'), (3, 38, 'o')]
    BD2 = [(0, 38, 'o'), (.75, 38, 'M'), (1.5, 38, 'o'), (2, 39, 'o'), (2.5, 41, 'o'), (3, 44, 'o'), (3.5, 45, 'o')]
    for i, bar, _ in breakdown.bars():
        cells = BD1 if i == 0 else BD2
        for off, n, kind in cells:
            plan.append(chug(gtr, 4 * bar + off, n, 0.36 if kind == 'o' else 0.3, 0.0, r,
                             fifth=kind == 'M', open=kind == 'o'))
            plan.append(bass(gtr, 4 * bar + off, n - 12, 0.46, 0.0, r, beats=0.5, riff=True))
            hit(plan, r, 4 * bar + off, 'kick', 0.95)
        hit(plan, r, 4 * bar + 2, 'snare', 0.95, 0.05)
        for off in (0, 2):
            hit(plan, r, 4 * bar + off, 'china', 0.45, -0.15)
    swell_into(plan, final.beat, 2.4, spb, 0.5, 1)

    # Final chorus, twin harmonised; the A chord rings, the fill slams back
    # into the riff.
    blast(final, True)
    fill(plan, r, final.beat + 14, ('snare', 'snare', 'snare', 'tom-hi', 'tom-hi', 'tom-lo', 'tom-lo', 'tom-floor'),
         g0=0.6, g1=1.0)
    return song(ch, 0.15, 1.3, plan, seed)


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
    Recipe('arena-music', 'music', 'music', 1, True, arena_rock,
           'MY CALL, arena, rock: driving and rebellious, a shouted hook, double time into the last chorus'),
    Recipe('arena-anthem', 'music', 'music', 1, True, arena_anthem,
           'MY CALL, arena, rock: symphonic power without horns, twin guitars sing the anthem'),
    Recipe('dungeon-music', 'music', 'music', 1, True, dungeon_rock,
           'MY CALL, dungeon, rock: quiet clean verses, loud bittersweet choruses in D minor'),
    Recipe('dungeon-doom', 'music', 'music', 1, True, dungeon_doom,
           'MY CALL, dungeon, rock: a phrygian metal riff, double-time choruses, a breakdown'),
]

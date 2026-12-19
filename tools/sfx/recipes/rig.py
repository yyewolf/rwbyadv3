"""The electric guitar rig of the rock loops: each part is played as one
performance on the clean DI bank, then that whole performance goes through
one amp and one cabinet, the way a guitarist records a take.

Why parts, not notes (measured on the old note-by-note render):
- Notes were amplified one by one and summed, so a power chord never
  intermodulated inside the amp: the 55 Hz difference tone of an A power
  chord sat 15 dB lower than through one amp. That growl is what a distorted
  chord is.
- Every note was shaped after the amp with a gain fade, so its timbre froze
  (a chug's spectral centroid held at ~1.6 kHz while it fell 100 dB): the
  signature of a synth envelope. A real note decays in the string, before the
  amp, so it sustains, then cleans up and darkens as it dies. Here the DI is
  damped (palm mute, player mutes, choke) and the amp reacts.
- One guitarist plays one note per string: a new pick chokes the last one.
  Overlapping tails of the same part read as a keyboard with the pedal down.
- The lead had no vibrato at all (the old helper modulated amplitude by
  0.7%, 0 cents of pitch). Pitch here moves for real: picked notes, hammer
  ons, slides, bends into long notes, and upward vibrato that eases in.
"""
from dataclasses import dataclass

import numpy as np
from scipy.signal import butter, resample_poly, sosfilt

from .kit import SR


@dataclass(frozen=True)
class Strike:
    """One event of a guitar part. `notes` are sounded together (strummed
    low to high); `beats` is the written length, 0 for "until the next
    strike"; `ring` is how long a chord is let ring before the hand mutes it;
    `take` picks the player of a doubled part; `open` lifts the palm off a
    rhythm stroke, so a riff's accents ring until the next stroke."""
    inst: object
    part: str
    notes: tuple
    beats: float = 0.0
    ring: float = 0.0
    take: int = 0
    open: bool = False


# Per part: where the takes sit, how hard and how dark the amp is, how loose
# the hands are, and an output trim. The trims are set by measured section
# RMS of the songs' stems: a verse riff on the chugs sits near the bass and
# a few dB under the drums, chorus chords lead the wall, the clean guitar of
# a quiet verse sits ~5 dB under a chorus, the harmony lead ~3 dB under the
# lead.
# The cabinet is voiced to measured CC0 distorted guitar recordings: 2-4 kHz
# within ~5 dB of the mids, 4-6 kHz about -14 dB, 6-10 kHz about -21 dB. The
# old brickwall cab sat 15-25 dB under them up there, which reads as a
# blanket over the speaker, not a guitar.
PARTS = {
    # Palm-muted 8ths: double tracked, two players hard left and right.
    'chug': dict(pans=(-0.62, 0.62), ref=0.3, jitter=0.004, trim=0.18,
                 amp=dict(drive=26.0, tight=150.0, mid=(720.0, 5.0), scoop=(420.0, -3.0), low=75.0, high=8000.0)),
    # Let-ring power chords: two players, wider than the chugs.
    'chord': dict(pans=(-0.8, 0.8), ref=0.4, jitter=0.006, trim=0.158,
                  amp=dict(drive=11.0, tight=100.0, mid=(800.0, 4.0), scoop=(480.0, -2.0), low=70.0, high=8000.0)),
    # The singing lead: one player, more mids, a little delay behind it.
    'lead': dict(pans=None, ref=0.32, jitter=0.007, trim=0.128,
                 amp=dict(drive=20.0, tight=230.0, mid=(950.0, 6.0), scoop=None, low=95.0, high=7000.0)),
    # The bass voice: the DI an octave down, barely driven, dark.
    'bass': dict(pans=(0.0,), ref=0.45, jitter=0.005, trim=0.227,
                 amp=dict(drive=3.0, tight=30.0, mid=(500.0, 0.0), scoop=None, low=40.0, high=1500.0, stages=1)),
    # The second lead: a harmony player on the other side of the stage, the
    # twin-guitar sound. Same rig as the lead, its own hands.
    'lead2': dict(pans=None, ref=0.32, jitter=0.007, trim=0.128,
                  amp=dict(drive=20.0, tight=230.0, mid=(900.0, 5.0), scoop=None, low=95.0, high=6500.0)),
    # The clean guitar of a quiet verse: let-ring arpeggios at the edge of
    # breakup, a delay behind them.
    'clean': dict(pans=None, ref=0.3, jitter=0.006, trim=0.17,
                  amp=dict(drive=2.2, tight=90.0, mid=(750.0, 2.0), scoop=(420.0, -2.0), low=85.0, high=7500.0,
                           stages=1)),
}


def _bw(kind, f, order, fs=SR):
    return butter(order, f, kind, fs=fs, output='sos')


def _peak(f, db, q):
    """An RBJ peaking EQ band as one sos section."""
    a_ = 10 ** (db / 40)
    w = 2 * np.pi * f / SR
    al, c = np.sin(w) / (2 * q), np.cos(w)
    b = np.array([1 + al * a_, -2 * c, 1 - al * a_])
    a = np.array([1 + al / a_, -2 * c, 1 - al / a_])
    return np.concatenate([b / a[0], a / a[0]])[None, :]


def _clip(x, g):
    """Asymmetric soft clipping: the second, sharper term leans one way,
    which gives the even harmonics of a tube stage."""
    return (np.tanh(g * x) + 0.22 * np.tanh(2.0 * g * x)) / 1.22


def amp(di, drive=10.0, tight=110.0, mid=(800.0, 4.0), scoop=(480.0, -2.0), low=70.0, high=5000.0, stages=2):
    """A guitar amp and cabinet for a mono DI performance.

    Before the clipping, a gentle low cut tightens the bass and a mid hump
    pushes the notes into the drive, like a boost pedal: without it, low
    strings intermodulate into mud and the top fizzes. Two gain stages share
    the drive (4x oversampled for real, with proper interpolation), a
    coupling cap and a treble roll between them. After it, the tone stack
    scoop, then the cabinet: a low resonance, a presence lift and a rolled
    top with a soft knee, not a brickwall."""
    x = sosfilt(np.vstack([_bw('high', tight, 1), _peak(mid[0], mid[1], 0.7)]), np.asarray(di, np.float64))
    up = resample_poly(x, 4, 1)
    if stages == 1:
        y = _clip(up, drive)
    else:
        y = _clip(up, drive ** 0.6)
        y = sosfilt(np.vstack([_bw('high', 30.0, 1, 4 * SR), _bw('low', 9000.0, 1, 4 * SR)]), y)
        y = _clip(y, drive ** 0.4 * 1.4)
    y = resample_poly(y, 1, 4)
    sos = [_bw('high', 20.0, 1), _bw('high', low, 2), _peak(low * 1.6, 3.5, 1.4), _peak(3200.0, 5.0, 0.8),
           _bw('low', high, 2), _bw('low', high * 1.6, 2)]
    if scoop:
        sos.append(_peak(scoop[0], scoop[1], 0.8))
    return sosfilt(np.vstack(sos), y).astype(np.float32)


def _circular(fn, x, warm):
    """Run a filter chain over a loop period as if it had been playing
    forever: the end of the period warms the filters up for its start."""
    w = min(len(x), warm)
    return fn(np.concatenate([x[-w:], x]))[w:w + len(x)]


def _voice(x, semis, start=0.0):
    """Read a sample along a pitch curve (semitones per output sample): one
    resample for keycenter offset, bends, slides and vibrato together."""
    inc = np.exp2(np.asarray(semis, np.float64) / 12.0)
    pos = start + np.concatenate(([0.0], np.cumsum(inc[:-1])))
    need = min(len(x), int(pos[-1]) + 2)
    return np.interp(pos, np.arange(need), x[:need], right=0.0)


def _smooth(u):
    u = np.clip(u, 0.0, 1.0)
    return u * u * (3 - 2 * u)


def _pick_sharp(t, amount):
    """A picked string starts a little sharp and settles: tension spike."""
    return amount * np.exp(-t / 0.025)


def _lay(buf, x, at):
    """Add x into a circular period buffer starting at sample `at`."""
    p = len(buf)
    at %= p
    while len(x):
        n = min(len(x), p - at)
        buf[at:at + n] += x[:n]
        x, at = x[n:], 0


class _Player:
    """One guitarist's DI track for one take of one part."""

    def __init__(self, part, period, spb, r):
        self.part, self.cfg, self.spb, self.r = part, PARTS[part], spb, r
        self.p = int(round(period * SR))
        self.period = period
        self.di = np.zeros(self.p)
        self.dropped = 0

    def string(self, inst, n, vel, bank=None):
        got = inst.region(bank if bank is not None else n, vel, self.r)
        if got is None:
            self.dropped += 1
            return None
        x, c = got
        return x[:, 0].astype(np.float64), c


def _onsets(events, spb, jitter, r, period):
    """Humanized onsets in seconds for (beat, strike, gain) events, with the
    time to the next onset of the same player (wrapping round the loop)."""
    t = []
    for beat, s, g in events:
        lag = 0.003 if (beat * 2) % 2 == 1 and s.part == 'chug' else 0.0  # off-beat strokes come up late
        t.append(beat * spb + lag + r.normal(0.0, jitter))
    order = np.argsort(t)
    t = [t[i] for i in order]
    ev = [events[i] for i in order]
    nxt = [t[i + 1] - t[i] if i + 1 < len(t) else t[0] + period - t[i] for i in range(len(t))]
    return t, ev, nxt


def _fader(onsets, gains, p):
    """The part's level ride: each strike's gain held to the next, smoothed."""
    f = np.zeros(p)
    idx = [int(round(t * SR)) % p for t in onsets]
    order = np.argsort(idx)
    for k, i in enumerate(order):
        a = idx[i]
        b = idx[order[(k + 1) % len(order)]]
        if b > a:
            f[a:b] = gains[i]
        else:
            f[a:] = gains[i]
            f[:b] = gains[i]
    return _circular(lambda z: sosfilt(_bw('low', 30.0, 1), z), f, SR // 2)


def _chug(pl, s, t0, nxt, g):
    """A palm-muted stroke: the hand on the bridge kills the string's top in
    milliseconds and its body in tens of them; how hard it presses changes
    every stroke. The next stroke chokes it. An open stroke (a riff accent)
    rings full until then, strummed down the strings."""
    r = pl.r
    if s.open:
        return _open(pl, s, t0, nxt, g)
    length = min(nxt + 0.006, 0.6)
    n_s = int(length * SR)
    t = np.arange(n_s) / SR
    lvl = (g / pl.cfg['ref']) ** 0.5 * r.uniform(0.88, 1.04)
    out = np.zeros(n_s)
    fc, tl, th = r.uniform(700.0, 1200.0), r.uniform(0.05, 0.085), r.uniform(0.02, 0.04)
    off = 0
    for j, n in enumerate(s.notes):
        got = pl.string(s.inst, n, 0.5)
        if got is None:
            continue
        x, c = got
        tt = t[:n_s - off]
        y = _voice(x, (n - c) + _pick_sharp(tt, 0.1), 0)
        lo = sosfilt(_bw('low', fc, 2), y)
        y = lo * np.exp(-tt / tl) + (y - lo) * np.exp(-tt / th)
        out[off:] += y * (1.0 if j == 0 else 0.8)
        off += int(r.uniform(0.003, 0.007) * SR)
    rel = min(n_s, int(0.006 * SR))
    out[-rel:] *= np.linspace(1, 0, rel)
    _lay(pl.di, out * lvl, int(round(t0 * SR)))


def _open(pl, s, t0, nxt, g):
    """An unmuted rhythm stroke: rings until the next stroke chokes it, or
    until `ring` seconds when the riff rests."""
    r = pl.r
    hold = min(nxt, s.ring or 3.0)
    rel = 0.008 if hold >= nxt else 0.05
    n_s = int((hold + rel) * SR)
    t = np.arange(n_s) / SR
    lvl = (g / pl.cfg['ref']) ** 0.5 * r.uniform(0.9, 1.04)
    out = np.zeros(n_s)
    off, step = 0, r.uniform(0.004, 0.009)
    for j, n in enumerate(s.notes):
        got = pl.string(s.inst, n, 0.85)
        if got is None:
            continue
        x, c = got
        tt = t[:n_s - off]
        out[off:] += _voice(x, (n - c) + _pick_sharp(tt, 0.1), 0)[:len(tt)] * (1.0 - 0.1 * j)
        off += int(step * r.uniform(0.7, 1.3) * SR)
    k = int(rel * SR)
    out[-k:] *= np.linspace(1, 0, k)
    _lay(pl.di, out * lvl * 0.8, int(round(t0 * SR)))


def _ring(pl, s, t0, nxt, g):
    """A let-ring note of a clean arpeggio: each note is on its own string,
    so nothing chokes it; it rings `ring` seconds, then the hand damps it."""
    r = pl.r
    ring = s.ring or 1.0
    rel = r.uniform(0.06, 0.1)
    n_s = int((ring + rel) * SR)
    t = np.arange(n_s) / SR
    out = np.zeros(n_s)
    for n in s.notes:
        got = pl.string(s.inst, n, r.uniform(0.35, 0.55))
        if got is None:
            continue
        x, c = got
        out += _voice(x, (n - c) + _pick_sharp(t, 0.06), 0)
    k = int(rel * SR)
    out[-k:] *= np.linspace(1, 0, k) ** 2
    _lay(pl.di, out * (g / pl.cfg['ref']) ** 0.5 * r.uniform(0.85, 1.05), int(round(t0 * SR)))


def _chord(pl, s, t0, nxt, g):
    """A strummed chord, downstroke, let ring for `ring` seconds then muted by
    the hand (or choked by the next chord). The DI rings down in the string,
    so the amp sustains it and lets it darken instead of freezing it."""
    r = pl.r
    ring = max(s.ring, 0.25)
    choke = nxt < ring + 0.1
    mute = min(ring + 0.1, nxt)
    rel = 0.012 if choke else r.uniform(0.07, 0.12)
    n_s = int((mute + rel) * SR)
    t = np.arange(n_s) / SR
    lvl = (g / pl.cfg['ref']) ** 0.5 * r.uniform(0.9, 1.05)
    out = np.zeros(n_s)
    off, step = 0, r.uniform(0.006, 0.014)
    for j, n in enumerate(s.notes):
        got = pl.string(s.inst, n, r.uniform(0.75, 0.9))
        if got is None:
            continue
        x, c = got
        tt = t[:n_s - off]
        y = _voice(x, (n - c) + _pick_sharp(tt, 0.08), 0)
        out[off:] += y * (1.0 - 0.07 * j) * np.exp(-tt / (ring * 0.9))
        off += int(step * r.uniform(0.7, 1.3) * SR)
    k = int(rel * SR)
    out[-k:] *= np.linspace(1, 0, k) ** 2
    _lay(pl.di, out * lvl, int(round(t0 * SR)))


def _bass(pl, s, t0, nxt, g):
    """A bass note: the bank stops at C2, so the string an octave up is read
    an octave down. Held for its written length, then the fingers lift."""
    r = pl.r
    n = s.notes[0]
    hold = min(s.beats * pl.spb * r.uniform(0.85, 0.95) if s.beats else nxt, nxt)
    rel = 0.008 if hold >= nxt else 0.04
    n_s = int((hold + rel) * SR)
    got = pl.string(s.inst, n, 0.6, bank=n + 12)
    if got is None:
        return
    x, c = got
    t = np.arange(n_s) / SR
    y = _voice(x, (n - c) + _pick_sharp(t, 0.05), 0) * np.exp(-t / 1.6)
    k = int(rel * SR)
    y[-k:] *= np.linspace(1, 0, k)
    _lay(pl.di, y * (g / pl.cfg['ref']) ** 0.5 * r.uniform(0.92, 1.04), int(round(t0 * SR)))


def _lead(pl, events, onsets, nxt):
    """The lead line, one string at a time. Notes that join (a written note
    running into the next) may be hammered on, pulled off or slid instead of
    picked; picked long notes are sometimes bent up into from the scale tone
    below; sustained notes get a guitarist's vibrato — pitch only upwards (a
    string can only be pushed sharp), easing in after the note speaks."""
    r, spb = pl.r, pl.spb
    notes = [(t, s.notes[0], s.beats * spb, g) for t, (_b, s, g) in zip(onsets, events)]
    pcs = {n % 12 for _, n, _, _ in notes}
    inst = events[0][1].inst
    i = 0
    while i < len(notes):
        t0, n0, d0, g0 = notes[i]
        chain, glides = [i], [0.0]
        k = i
        while k + 1 < len(notes):
            tk, nk, dk, _ = notes[k]
            tn, nn, _, _ = notes[k + 1]
            if tn - (tk + dk) > 0.03:
                break
            iv = abs(nn - nk)
            if 1 <= iv <= 2 and r.uniform() < 0.4:
                glides.append(r.uniform(0.008, 0.016))  # hammer on / pull off
            elif 3 <= iv <= 5 and r.uniform() < 0.25:
                glides.append(r.uniform(0.06, 0.09))  # slide
            else:
                break
            k += 1
            chain.append(k)
        last = chain[-1]
        tl, _nl, dl, _ = notes[last]
        gap = nxt[last]  # to the next pick of this player (wraps round the loop)
        written_end = tl + dl - t0
        if gap - dl <= 0.15:  # the next pick comes right after: it chokes this
            end, rel = (tl - t0) + gap + 0.004, 0.006
        else:  # a rest follows: let it ring a moment, then the hand mutes it
            end, rel = written_end + 0.06, r.uniform(0.09, 0.14)
        n_s = int((end + rel) * SR)
        t = np.arange(n_s) / SR
        vel = r.uniform(0.78, 0.95)
        got = pl.string(inst, n0, vel)
        if got is None:
            i = last + 1
            continue
        x, c = got
        semis = np.full(n_s, float(n0 - c)) + _pick_sharp(t, 0.12)
        # A bend into a long picked note, from the scale tone below it.
        if pl.part == 'lead' and d0 >= 0.35 and len(chain) == 1 and r.uniform() < 0.4:  # the harmony player plays it straight
            b = 2 if (n0 - 2) % 12 in pcs else (1 if (n0 - 1) % 12 in pcs else 0)
            if b:
                semis -= b * (1 - _smooth((t - 0.012) / r.uniform(0.08, 0.14)))
        # Legato notes of the chain: the pitch moves, the string keeps ringing.
        starts = [notes[j][0] - t0 for j in chain]
        for j in range(1, len(chain)):
            step = notes[chain[j]][1] - notes[chain[j - 1]][1]
            semis += step * _smooth((t - starts[j]) / glides[j])
        # Vibrato on each sustained note of the chain.
        bounds = starts[1:] + [end]
        for a, b_ in zip(starts, bounds):
            if b_ - a < 0.3:
                continue
            o = a + r.uniform(0.07, 0.14)
            rate = r.uniform(5.0, 6.2)
            depth = r.uniform(0.22, 0.34) * (1.25 if b_ - a > 0.9 else 1.0)  # wider on held notes
            w = _smooth((t - o) / 0.16) * _smooth((b_ - 0.03 - t) / 0.05)
            phase = 2 * np.pi * np.cumsum(np.full(n_s, rate) * (1 + 0.04 * np.sin(2 * np.pi * 0.7 * t))) / SR
            semis += depth * w * (1 - np.cos(phase - phase[min(n_s - 1, int(o * SR))])) / 2
        if LOG is not None:
            LOG.append(dict(t0=t0, notes=[notes[j][1] for j in chain], glides=glides, c=c,
                            semis=semis, end=end))
        y = _voice(x, semis, 0)
        k = int(rel * SR)
        y[-k:] *= np.linspace(1, 0, k) ** 1.5
        _lay(pl.di, y * (g0 / pl.cfg['ref']) ** 0.5 * vel / 0.86, int(round(t0 * SR)))
        i = last + 1


LOG = None  # set to a list to record the lead's articulation choices (tests, QA)


def _delay(y, spb, p):
    """A lead delay a dotted 8th behind, darker each repeat, L and R a hair
    apart. Circular, because the loop has always been playing."""
    out = np.stack([y, y], 1)
    d = int(0.75 * spb * SR)
    rep = y.copy()
    for k in range(1, 4):
        rep = _circular(lambda z: sosfilt(_bw('low', 3200.0, 1), z), rep, SR)
        g = 0.16 * 0.45 ** (k - 1)
        out[:, 0] += g * np.roll(rep, k * d)
        out[:, 1] += g * np.roll(rep, k * d + int(0.011 * SR))
    return out


def play(strikes, bpm, period, seed):
    """Every guitar part of a loop: [(beat, Strike, gain, pan)] in, a list of
    (stereo clip exactly one period long, pan) out, plus how many written
    notes fell outside the bank (must be 0)."""
    spb = 60.0 / bpm
    out, dropped = [], 0
    for part, cfg in PARTS.items():
        mine = [(b, s, g, pan) for b, s, g, pan in strikes if s.part == part]
        if not mine:
            continue
        if cfg['pans'] is None:
            takes = [(mine[0][3], [(b, s, g) for b, s, g, _ in mine])]
        elif part == 'chug':  # every stroke played by both players
            takes = [(p, [(b, s, g * 0.71) for b, s, g, _ in mine]) for p in cfg['pans']]
        else:
            takes = [(p, [(b, s, g) for b, s, g, _ in mine if s.take % len(cfg['pans']) == k])
                     for k, p in enumerate(cfg['pans'])]
        for k, (pan, events) in enumerate(takes):
            if not events:
                continue
            r = np.random.default_rng(seed * 7919 + 101 + 13 * k + 1000 * list(PARTS).index(part))
            pl = _Player(part, period, spb, r)
            onsets, events, nxt = _onsets(events, spb, cfg['jitter'], r, period)
            if part in ('lead', 'lead2'):
                _lead(pl, events, onsets, nxt)
            else:
                fn = {'chug': _chug, 'chord': _chord, 'bass': _bass, 'clean': _ring}[part]
                for t0, (_b, s, g), dt in zip(onsets, events, nxt):
                    fn(pl, s, t0, dt, g)
            y = _circular(lambda z: amp(z, **cfg['amp']), pl.di, 2 * SR)
            y = y * _fader(onsets, [g for _b, _s, g in events], pl.p) * cfg['trim']
            clip = _delay(y, spb, pl.p) if part in ('lead', 'lead2', 'clean') else np.stack([y, y], 1)
            out.append((clip.astype(np.float32), pan))
            dropped += pl.dropped
    return out, dropped

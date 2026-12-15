"""Audio building blocks for the recipes: load clips, play sampled notes, mix in one room.

Everything is float32 stereo, shape (n, 2), at SR.
"""
import glob
import io
import os
import re
import subprocess
import warnings
from fractions import Fraction

import numpy as np
from scipy.io import wavfile

warnings.filterwarnings('ignore', category=wavfile.WavFileWarning)
from scipy.signal import butter, fftconvolve, resample_poly, sosfilt

SR = 44100
AUDIO = ('.wav', '.ogg', '.mp3', '.flac')
NOTE = {'C': 0, 'C#': 1, 'Db': 1, 'D': 2, 'D#': 3, 'Eb': 3, 'E': 4, 'F': 5, 'F#': 6, 'Gb': 6,
        'G': 7, 'G#': 8, 'Ab': 8, 'A': 9, 'A#': 10, 'Bb': 10, 'B': 11}


def cache_dir():
    return os.environ.get('SFX_CACHE') or os.path.expanduser('~/.cache/rwbyadv3-sfx')


def src_dir():
    return os.path.join(cache_dir(), 'src')


def midi(name):
    m = re.fullmatch(r'([A-G][#b]?)(-?\d)', name)
    return 12 * (int(m.group(2)) + 1) + NOTE[m.group(1)]


_LOADED = {}


def load(path, trim=True):
    """A clip as float32 stereo at SR, leading silence trimmed so it lands on its beat."""
    key = (path, trim)
    if key in _LOADED:
        return _LOADED[key]
    if path.lower().endswith('.wav'):
        sr, x = wavfile.read(path)
    else:
        raw = subprocess.run(['ffmpeg', '-v', 'error', '-i', path, '-f', 'wav', '-ac', '2', '-ar', str(SR), '-'],
                             capture_output=True, check=True).stdout
        sr, x = wavfile.read(io.BytesIO(raw))
    if x.dtype == np.int16:
        x = x.astype(np.float32) / 32768.0
    elif x.dtype == np.int32:
        x = x.astype(np.float32) / 2147483648.0
    elif x.dtype == np.uint8:
        x = (x.astype(np.float32) - 128) / 128.0
    else:
        x = x.astype(np.float32)
    if x.ndim == 1:
        x = np.stack([x, x], 1)
    x = x[:, :2]
    if sr != SR:
        x = resample_poly(x, SR, sr, axis=0).astype(np.float32)
    if trim:
        env = np.abs(x).max(1)
        on = int(np.argmax(env > env.max() * 0.02))
        x = x[max(0, on - 64):]
    _LOADED[key] = x
    return x


def clips(slug, pattern):
    """Every source file of a pack matching a glob, extracted archives included, sorted."""
    base = os.path.join(src_dir(), slug)
    found = glob.glob(os.path.join(base, '**', pattern), recursive=True)
    # Packs ship the same clip several times (loose, zipped, mp3 next to wav, macOS ._ forks):
    # keep one per name, the lossless one when there is a choice.
    rank = {'.wav': 0, '.flac': 1, '.ogg': 2, '.mp3': 3}
    best = {}
    for p in found:
        name = os.path.basename(p)
        if name.startswith('._') or not os.path.isfile(p) or not name.lower().endswith(AUDIO):
            continue
        stem, ext = os.path.splitext(name.lower())
        key = stem.replace('_-_', ' - ').replace('_', ' ')
        if key not in best or (rank.get(ext, 9), len(p)) < (rank.get(os.path.splitext(best[key])[1].lower(), 9), len(best[key])):
            best[key] = p
    out = sorted(best.values(), key=lambda p: os.path.basename(p).lower())
    if not out:
        raise FileNotFoundError(f'{slug}: nothing matches {pattern}')
    return out


def clip(slug, pattern, i=0):
    """One clip of a pack, by its index among the matches (wraps around)."""
    cs = clips(slug, pattern)
    return load(cs[i % len(cs)])


def hits(x, gap=0.25, length=0.6, thresh=0.25):
    """Split a recording of several strikes into one slice per strike, loudest first."""
    e = np.abs(x).max(1)
    win = int(0.005 * SR)
    e = np.convolve(e, np.ones(win) / win, 'same')
    on, i, out = e > e.max() * thresh, 0, []
    while i < len(e):
        if on[i]:
            a = max(0, i - int(0.01 * SR))
            out.append(cut(x, a / SR, length, fade_in=0.002, fade_out=0.12))
            i += int(gap * SR)
        else:
            i += 1
    return sorted(out, key=lambda s: -np.abs(s).max())


def pitch(x, semis):
    """Resample by a number of semitones: shorter and higher, or longer and lower, like tape."""
    if not semis:
        return x
    r = Fraction(2 ** (semis / 12)).limit_denominator(400)
    return resample_poly(x, r.denominator, r.numerator, axis=0).astype(np.float32)


def detune(x, cents):
    return pitch(x, cents / 100)


def _filt(x, kind, freq, order=2):
    sos = butter(order, freq, kind, fs=SR, output='sos')
    return sosfilt(sos, x, axis=0).astype(np.float32)


def lowpass(x, freq, order=2):
    return _filt(x, 'low', freq, order)


def highpass(x, freq, order=2):
    return _filt(x, 'high', freq, order)


def cut(x, start=0.0, length=None, fade_in=0.004, fade_out=0.03):
    """A slice of a clip in seconds, with short fades so it never clicks."""
    a = int(start * SR)
    b = len(x) if length is None else min(len(x), a + int(length * SR))
    y = x[a:b].copy()
    fi, fo = min(len(y), int(fade_in * SR)), min(len(y), int(fade_out * SR))
    if fi:
        y[:fi] *= np.linspace(0, 1, fi)[:, None]
    if fo:
        y[-fo:] *= np.linspace(1, 0, fo)[:, None]
    return y


def env(x, curve):
    """Multiply by a gain curve given as [(seconds, gain), ...], linear between points."""
    t = np.arange(len(x)) / SR
    pts = np.array(curve, dtype=np.float32)
    return (x * np.interp(t, pts[:, 0], pts[:, 1])[:, None]).astype(np.float32)


class Instrument:
    """A sampled instrument: notes from recordings, the nearest sample repitched.

    octave_fix: VSCO-2 CE names every sample but the harp one octave below what it sounds.
    """

    def __init__(self, pattern, name_re, octave_fix=0, prefer=None):
        self.samples = {}
        for p in sorted(glob.glob(pattern)):
            if prefer and not re.search(prefer, os.path.basename(p)):
                continue
            m = re.search(name_re, os.path.basename(p))
            if not m:
                continue
            n = midi(m.group(1)) + 12 * octave_fix
            self.samples.setdefault(n, []).append(p)
        if not self.samples:
            raise FileNotFoundError(pattern)

    def note(self, n, vel=1.0, rng=None):
        rng = rng or np.random.default_rng()
        base = min(self.samples, key=lambda k: abs(k - n))
        path = self.samples[base][rng.integers(len(self.samples[base]))]
        return pitch(load(path), n - base) * vel


class Mix:
    """A stereo bus: place clips in time, then put the whole thing in the shared room."""

    def __init__(self, seconds, seed=0):
        self.buf = np.zeros((int(seconds * SR), 2), np.float32)
        self.rng = np.random.default_rng(seed)

    def add(self, x, t, gain=1.0, pan=0.0, human=0.0):
        t = max(0.0, t + (self.rng.normal(0, human) if human else 0.0))
        i = int(t * SR)
        if i >= len(self.buf):
            return
        x = x[:len(self.buf) - i] * gain
        l, r = np.cos((pan + 1) * np.pi / 4), np.sin((pan + 1) * np.pi / 4)
        self.buf[i:i + len(x), 0] += x[:, 0] * l * 1.414
        self.buf[i:i + len(x), 1] += x[:, 1] * r * 1.414

    def play(self, inst, n, t, vel=0.8, pan=0.0, human=0.008):
        v = vel * self.rng.uniform(0.88, 1.08)
        self.add(inst.note(n, v, self.rng), t, 1.0, pan, human)

    def room(self, wet=0.18, decay=1.1):
        """The one shared room every sound goes through, so the set sounds like one place."""
        self.buf = room(self.buf, wet, decay)
        return self

    def out(self):
        """The mix, trailing silence removed and a short fade at the end."""
        x = self.buf
        e = np.abs(x).max(1)
        if e.max() <= 0:
            return x[:1]
        last = len(e) - int(np.argmax(e[::-1] > e.max() * 1e-3))
        x = x[:min(len(x), last + int(0.05 * SR))].copy()
        f = min(len(x), int(0.08 * SR))
        x[-f:] *= np.linspace(1, 0, f)[:, None]
        return x


def room(x, wet=0.18, decay=1.1):
    n = int(decay * SR)
    t = np.arange(n) / SR
    rng = np.random.default_rng(7)
    ir = rng.standard_normal((n, 2)).astype(np.float32) * np.exp(-6.9 * t / decay)[:, None]
    ir = lowpass(ir, 5000)
    ir[: int(0.012 * SR)] = 0  # pre-delay
    ir /= np.sqrt((ir ** 2).sum(0))
    pad = np.concatenate([x, np.zeros((n, 2), np.float32)])
    wetsig = np.stack([fftconvolve(pad[:, c], ir[:, c])[:len(pad)] for c in range(2)], 1)
    return (pad * (1 - wet) + wetsig * wet * 2.2).astype(np.float32)

"""Throwaway sampler: play notes from real instrument recordings (VSCO-2 CE, CC0)."""
import glob, os, re
import numpy as np
from scipy.io import wavfile
from scipy.signal import fftconvolve, butter, sosfilt, resample_poly
from fractions import Fraction

SR = 44100
NOTE = {'C': 0, 'C#': 1, 'Db': 1, 'D': 2, 'D#': 3, 'Eb': 3, 'E': 4, 'F': 5, 'F#': 6, 'Gb': 6,
        'G': 7, 'G#': 8, 'Ab': 8, 'A': 9, 'A#': 10, 'Bb': 10, 'B': 11}


def midi(name):
    m = re.fullmatch(r'([A-G][#b]?)(-?\d)', name)
    return 12 * (int(m.group(2)) + 1) + NOTE[m.group(1)]


def load(path):
    if not path.lower().endswith('.wav'):
        import subprocess, io
        raw = subprocess.run(['ffmpeg', '-v', 'error', '-i', path, '-f', 'wav', '-ac', '2', '-ar', str(SR), '-'],
                             capture_output=True, check=True).stdout
        path = io.BytesIO(raw)
    sr, x = wavfile.read(path)
    x = x.astype(np.float32)
    if x.dtype != np.float32 or np.abs(x).max() > 1.5:
        x /= 32768.0
    if x.ndim == 1:
        x = np.stack([x, x], 1)
    x = x[:, :2]
    if sr != SR:
        x = resample_poly(x, SR, sr, axis=0).astype(np.float32)
    # Trim leading silence so notes land on the beat.
    env = np.abs(x).max(1)
    on = np.argmax(env > env.max() * 0.02)
    return x[max(0, on - 64):]


def f0(x):
    """Rough fundamental via autocorrelation on the first 200 ms after the attack."""
    m = x[int(0.03 * SR):int(0.23 * SR)].mean(1)
    m = m - m.mean()
    if len(m) < 2048:
        return None
    ac = np.correlate(m, m, 'full')[len(m) - 1:]
    lo, hi = int(SR / 2000), int(SR / 40)
    lag = lo + np.argmax(ac[lo:hi])
    return SR / lag


def hz2midi(h):
    return 69 + 12 * np.log2(h / 440)


class Instrument:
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
        self.cache = {}

    def note(self, n, vel=1.0, rng=None):
        rng = rng or np.random.default_rng()
        base = min(self.samples, key=lambda k: abs(k - n))
        path = self.samples[base][rng.integers(len(self.samples[base]))]
        if path not in self.cache:
            self.cache[path] = load(path)
        x = self.cache[path]
        semis = n - base
        if semis:
            r = Fraction(2 ** (semis / 12)).limit_denominator(200)
            x = resample_poly(x, r.denominator, r.numerator, axis=0).astype(np.float32)
        return x * vel


class Mix:
    def __init__(self, seconds, seed=0):
        self.buf = np.zeros((int(seconds * SR), 2), np.float32)
        self.rng = np.random.default_rng(seed)

    def add(self, x, t, gain=1.0, pan=0.0, human=0.008):
        t = max(0.0, t + self.rng.normal(0, human))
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

    def room(self, wet=0.18, decay=0.9):
        """One shared small hall for everything: same space, not a plugin preset."""
        n = int(decay * SR)
        t = np.arange(n) / SR
        rng = np.random.default_rng(7)
        ir = rng.standard_normal((n, 2)).astype(np.float32) * np.exp(-6.9 * t / decay)[:, None]
        sos = butter(2, 5000, 'low', fs=SR, output='sos')
        ir = sosfilt(sos, ir, axis=0)
        ir[: int(0.012 * SR)] = 0  # pre-delay
        ir /= np.sqrt((ir ** 2).sum(0))
        wetsig = np.stack([fftconvolve(self.buf[:, c], ir[:, c])[:len(self.buf)] for c in range(2)], 1)
        self.buf = self.buf * (1 - wet) + wetsig * wet * 2.2

    def write(self, path, tail_fade=0.15):
        x = self.buf
        env = np.abs(x).max(1)
        last = len(env) - np.argmax(env[::-1] > 1e-3)
        x = x[:min(len(x), last + int(0.05 * SR))]
        f = int(tail_fade * SR)
        x[-f:] *= np.linspace(1, 0, f)[:, None]
        x = x / (np.abs(x).max() + 1e-9) * 0.89
        wavfile.write(path, SR, (x * 32767).astype(np.int16))

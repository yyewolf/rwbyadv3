"""Render the sound set.

  python3 -I tools/sfx/render.py stage [id ...]   every recipe (or the ids given) → $SFX_CACHE/stage
  python3 -I tools/sfx/render.py publish <out>    the approved staged sounds → <out> + index.json

Stage is what the owner hears on the audition page; publish copies exactly those
files, so what ships is what was approved.
"""
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from dataclasses import dataclass
from typing import Callable

import numpy as np
from scipy.io import wavfile

sys.path.insert(0, os.path.dirname(__file__))
from sampler import SR, cache_dir  # noqa: E402

# Loudness by kind, in LUFS (spec: Pipeline). True peak is capped at TP for all.
# Music sits well under the combat one-shots so fights read over it, above the
# fire ambience so it is actually there.
TARGET = {'ui': -24, 'combat': -20, 'grimm': -21, 'jingle': -17, 'accent': -19, 'loop': -32,
          'music': -26}
TP = -1.5


@dataclass
class Recipe:
    id: str
    group: str
    kind: str
    variants: int
    stereo: bool
    build: Callable[[int], np.ndarray]
    note: str = ''


def stage_dir():
    return os.path.join(cache_dir(), 'stage')


def measure(path):
    """(integrated LUFS, loudest momentary LUFS, true peak dBTP) of an audio file."""
    log = subprocess.run(['ffmpeg', '-nostats', '-v', 'verbose', '-i', path, '-af', 'ebur128=peak=true:framelog=verbose',
                          '-f', 'null', '-'], capture_output=True, text=True).stderr
    summary = log[log.rindex('Summary:'):]
    integrated = float(re.search(r'I:\s+(-?[\d.]+) LUFS', summary).group(1))
    peak = float(re.search(r'Peak:\s+(-?[\d.inf]+) dBFS', summary).group(1))
    moments = [float(m) for m in re.findall(r'M:\s*(-?[\d.]+)', log[:log.rindex('Summary:')])]
    return integrated, max(moments, default=-70.0), peak


def loudness(path, seconds):
    """Integrated loudness for long sounds; for a one-shot under 1.5 s, its loudest 400 ms moment."""
    i, m, peak = measure(path)
    return (i if seconds >= 1.5 and i > -69 else m), peak


def limit(x, ceiling, max_reduction_db=6.0):
    """A gentle peak limiter: 2 ms look-ahead, 60 ms release, never more than max_reduction_db."""
    a = np.abs(x).max(1)
    need = np.minimum(1.0, ceiling / np.maximum(a, 1e-9))
    need = np.maximum(need, 10 ** (-max_reduction_db / 20))
    la = int(0.002 * SR)
    g = need.copy()
    for i in range(len(g) - 2, -1, -1):  # look-ahead: ramp down over 2 ms before each peak
        g[i] = min(g[i], g[i + 1] + (1 - g[i + 1]) / la)
    rel = np.exp(-1 / (0.06 * SR))
    for i in range(1, len(g)):  # release forwards
        g[i] = min(g[i], 1 - (1 - g[i - 1]) * rel)
    return (x * g[:, None]).astype(np.float32)


def _write_wav(path, x):
    wavfile.write(path, SR, np.clip(x, -1, 1).astype(np.float32))


def finish(x, kind, stereo, out_mp3):
    """Level a rendered clip to its kind's loudness, cap its peak, encode it. Returns (LUFS, dBTP)."""
    x = np.asarray(x, np.float32)
    if not stereo:
        x = x.mean(1, keepdims=True)
    x = x / (np.abs(x).max() + 1e-9) * 0.5
    seconds = len(x) / SR
    with tempfile.TemporaryDirectory() as tmp:
        wav = os.path.join(tmp, 'a.wav')
        _write_wav(wav, x)
        lufs, peak = loudness(wav, seconds)
        x = x * 10 ** ((TARGET[kind] - lufs) / 20)
        x = limit(x, 10 ** ((TP - 0.5) / 20))
        _write_wav(wav, x)
        _, tp = loudness(wav, seconds)
        if tp > TP - 0.3:  # the limiter gave up (over 6 dB): trade loudness for the peak
            x = x * 10 ** ((TP - 0.3 - tp) / 20)
            _write_wav(wav, x)
        bitrate = {'music': '128k'}.get(kind, '160k' if stereo else '96k')
        subprocess.run(['ffmpeg', '-v', 'error', '-y', '-i', wav, '-c:a', 'libmp3lame', '-b:a', bitrate,
                        '-ar', str(SR), '-ac', '2' if stereo else '1', '-map_metadata', '-1',
                        '-write_xing', '1', out_mp3], check=True)
    lufs, peak = loudness(out_mp3, seconds)
    return round(lufs, 1), round(peak, 1)


def stage(recipes, only=None):
    """Render recipes into the stage directory and record them in stage/meta.json."""
    base = stage_dir()
    meta_path = os.path.join(base, 'meta.json')
    meta = {}
    if os.path.exists(meta_path):
        meta = {m['id']: m for m in json.load(open(meta_path))}
    for r in recipes:
        if only and r.id not in only:
            continue
        gdir = os.path.join(base, r.group)
        os.makedirs(gdir, exist_ok=True)
        for f in os.listdir(gdir):
            if re.fullmatch(re.escape(r.id) + r'-\d+\.mp3', f):
                os.remove(os.path.join(gdir, f))
        files, levels = [], []
        for n in range(1, r.variants + 1):
            name = f'{r.id}-{n}.mp3'
            levels.append(finish(r.build(n), r.kind, r.stereo, os.path.join(gdir, name)))
            files.append(f'{r.group}/{name}')
        meta[r.id] = {'id': r.id, 'group': r.group, 'kind': r.kind, 'note': r.note, 'files': files,
                      'lufs': [l for l, _ in levels], 'tp': [p for _, p in levels], 'target': TARGET[r.kind]}
        print(f'staged {r.id}: {len(files)} × {levels}', flush=True)
    os.makedirs(base, exist_ok=True)
    json.dump(sorted(meta.values(), key=lambda m: (m['group'], m['id'])), open(meta_path, 'w'), indent=1)
    return meta


def publish(recipes, approved, out):
    """Copy every approved, staged sound to out with a content hash in its name; write out/index.json."""
    out = str(out)
    meta = {m['id']: m for m in json.load(open(os.path.join(stage_dir(), 'meta.json')))}
    known = {r.id: r for r in recipes}
    sounds = {}
    for id in sorted(approved):
        if not approved[id] or id not in known or id not in meta:
            continue
        r = known[id]
        gdir = os.path.join(out, r.group)
        os.makedirs(gdir, exist_ok=True)
        for f in os.listdir(gdir):
            if re.fullmatch(re.escape(id) + r'-\d+\.[0-9a-f]{8}\.mp3', f):
                os.remove(os.path.join(gdir, f))
        names = []
        for f in meta[id]['files']:
            src = os.path.join(stage_dir(), f)
            digest = hashlib.sha256(open(src, 'rb').read()).hexdigest()[:8]
            stem = os.path.basename(f)[:-4]
            name = f'{r.group}/{stem}.{digest}.mp3'
            shutil.copyfile(src, os.path.join(out, name))
            names.append(name)
        sounds[id] = {'g': r.group, 'f': names}
    os.makedirs(out, exist_ok=True)
    json.dump({'v': 1, 'sounds': sounds}, open(os.path.join(out, 'index.json'), 'w'), indent=1, sort_keys=True)
    return sounds


def main(argv):
    from recipes import RECIPES
    if len(argv) >= 1 and argv[0] == 'stage':
        stage(RECIPES, set(argv[1:]) or None)
    elif len(argv) == 2 and argv[0] == 'publish':
        approved = json.load(open(os.path.join(os.path.dirname(__file__), 'approved.json')))
        got = publish(RECIPES, approved, argv[1])
        print(f'published {len(got)} sounds to {argv[1]}')
    else:
        print(__doc__)
        sys.exit(2)


if __name__ == '__main__':
    main(sys.argv[1:])

"""Tests of the render pipeline: approvals, the index, hashed names and loudness.

The recipe here is a plain sine burst: test data only, never a shipped sound.
Run: python3 -I -m pytest tools/sfx -q
"""
import json
import os
import re
import subprocess
import sys

import numpy as np
import pytest

sys.path.insert(0, os.path.dirname(__file__))
import render  # noqa: E402
from sampler import SR  # noqa: E402


def sine(freq, seconds=1.5, amp=0.3):
    def build(seed):
        t = np.arange(int(seconds * SR)) / SR
        x = (amp * (1 + 0.05 * seed) * np.sin(2 * np.pi * freq * t)).astype(np.float32)
        return np.stack([x, x], 1)
    return build


def recipe(id, freq=440, kind='combat', variants=2):
    return render.Recipe(id=id, group='boxes', kind=kind, variants=variants, stereo=False, build=sine(freq))


@pytest.fixture
def cache(tmp_path, monkeypatch):
    monkeypatch.setenv('SFX_CACHE', str(tmp_path / 'cache'))
    return tmp_path


def files(out, group='boxes'):
    return sorted(os.listdir(out / group))


def test_publish_writes_only_approved(cache):
    rs = [recipe('x'), recipe('y', 550)]
    render.stage(rs)
    render.publish(rs, {'x': True}, cache / 'out')
    assert all(f.startswith('x-') for f in files(cache / 'out'))
    index = json.load(open(cache / 'out' / 'index.json'))
    assert set(index['sounds']) == {'x'}


def test_index_shape(cache):
    rs = [recipe('x', variants=3)]
    render.stage(rs)
    render.publish(rs, {'x': True}, cache / 'out')
    index = json.load(open(cache / 'out' / 'index.json'))
    assert index['v'] == 1
    entry = index['sounds']['x']
    assert entry['g'] == 'boxes'
    assert len(entry['f']) == 3
    for f in entry['f']:
        assert (cache / 'out' / f).is_file()


def test_names_carry_content_hash(cache):
    rs = [recipe('x')]
    render.stage(rs)
    render.publish(rs, {'x': True}, cache / 'out')
    first = files(cache / 'out')
    for f in first:
        assert re.match(r'^x-\d+\.[0-9a-f]{8}\.mp3$', f), f
    render.stage(rs)
    render.publish(rs, {'x': True}, cache / 'out')
    assert files(cache / 'out') == first
    rs = [recipe('x', 660)]
    render.stage(rs)
    render.publish(rs, {'x': True}, cache / 'out')
    assert set(files(cache / 'out')).isdisjoint(first)


def test_republish_removes_stale(cache):
    render.stage([recipe('x')])
    render.publish([recipe('x')], {'x': True}, cache / 'out')
    rs = [recipe('x', 660, variants=1)]
    render.stage(rs)
    render.publish(rs, {'x': True}, cache / 'out')
    assert len(files(cache / 'out')) == 1


def ebur128(path):
    log = subprocess.run(['ffmpeg', '-nostats', '-i', str(path), '-af', 'ebur128=peak=true', '-f', 'null', '-'],
                         capture_output=True, text=True).stderr
    summary = log[log.rindex('Summary:'):]
    lufs = float(re.search(r'I:\s+(-?[\d.]+) LUFS', summary).group(1))
    peak = float(re.search(r'Peak:\s+(-?[\d.]+) dBFS', summary).group(1))
    return lufs, peak


def test_loudness_targets(cache):
    rs = [recipe('x', kind='combat', variants=1)]
    render.stage(rs)
    staged = cache / 'cache' / 'stage' / 'boxes'
    (f,) = os.listdir(staged)
    lufs, peak = ebur128(staged / f)
    assert abs(lufs - -20) <= 1, lufs
    assert peak <= -1.5 + 0.3, peak  # mp3 encoding may nudge the peak a little

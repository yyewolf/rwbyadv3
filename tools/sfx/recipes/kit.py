"""What every recipe module shares: pack names, the sampled instruments, small mixing helpers."""
import glob
import os
import re
import sys

import numpy as np

sys.path.insert(0, os.path.join(os.path.dirname(__file__), '..'))
from sampler import (SR, Instrument, Mix, clip, clips, cut, detune, env, highpass, hits, load,  # noqa: E402,F401
                     lowpass, pitch, room, src_dir)
from render import Recipe  # noqa: E402,F401

CASINO = '54-casino-sound-effects-cards-dice-chips'
RPG = '50-rpg-sound-effects'
PAPER = 'various-paper-sound-effects'
STEPS = 'footsteps-leather-cloth-armor'
FIRE = 'fire-crackling'
SHIELD = '10-impactshield-blocks'
MW = '100-cc0-metal-and-wood-sfx'
MELEE = '3-melee-sounds'
MEDIEVAL = 'medieval-sound-effects-weapon-impacts'
SWISH = 'swishes-sound-pack'
UI = '51-ui-sound-effects-buttons-switches-and-clicks'
MONSTERS = 'monsters'

_inst = {}


def vsco(name):
    """The real instruments (VSCO-2 CE, CC0). All but the harp sound an octave above their names."""
    if name not in _inst:
        v = os.path.join(src_dir(), 'vsco') + '/'
        spec = {
            'horn': (v + 'Brass/F Horn/stac/*.wav', r'_([A-G][#b]?\d)_', 1, r'_v2_'),
            'cello': (v + 'Strings/Cello Section/pizzT/*.wav', r'_([A-G][#b]?\d)_', 1, r'_v2_'),
            'pizz': (v + 'Strings/Violin Section/Pizz/*.wav', r'_([A-G][#b]?\d)_', 1, r'_v2_'),
            'harp': (v + 'Strings/Harp/*.wav', r'_([A-G][#b]?\d)_', 0, None),
            'marimba': (v + 'Percussion/Marimba/*.wav', r'_([A-G][#b]?\d)_', 1, None),
            'glock': (v + 'Percussion/Glock/*.wav', r'medium_([A-G][#b]?\d)', 1, None),
        }[name]
        _inst[name] = Instrument(spec[0], spec[1], octave_fix=spec[2], prefer=spec[3])
    return _inst[name]


class SfzInstrument:
    """A note instrument from an SFZ bank: key ranges, velocity layers and
    round robins. The nearest keyed sample is repitched to the written note,
    and vel (0..1) picks the bank's velocity layer."""

    def __init__(self, sfz):
        self.dir = os.path.dirname(os.path.abspath(sfz))
        self.regions = []
        group, cur = {}, None
        for line in open(sfz):
            s = line.split('//')[0].strip()
            if not s:
                continue
            if s.startswith('<group>'):
                group, cur = {}, None
            elif s.startswith('<region>'):
                cur = dict(group)
                self.regions.append(cur)
            elif '=' in s:
                target = cur if cur is not None else group
                for k, v in re.findall(r'(\w+)=("[^"]*"|\S+)', s):
                    target[k] = v.strip('"')
        # SFZ shorthand: key=N is lokey=hikey=pitch_keycenter=N. Without
        # this, a key= group (the FSBS bank's C5) has no range, matches every
        # note and plays unpitched: half of all guitar notes came out as C5.
        for r in self.regions:
            if 'key' in r:
                for k in ('lokey', 'hikey', 'pitch_keycenter'):
                    r.setdefault(k, r['key'])

    def region(self, n, vel=1.0, rng=None):
        """The raw sample for a written note and its keycenter, unpitched:
        (stereo clip, keycenter), or None when the note is outside the bank."""
        rng = rng or np.random.default_rng()
        v = int(24 + max(0.0, min(1.0, vel)) * 103)
        cand = [r for r in self.regions
                if int(r.get('lokey', 0)) <= n <= int(r.get('hikey', 127))
                and int(r.get('lovel', 0)) <= v <= int(r.get('hivel', 127))]
        if not cand:
            return None
        u = rng.uniform(0.0, 1.0)
        same = [r for r in cand if float(r.get('lorand', 0)) <= u < float(r.get('hirand', 1))]
        r = (same or cand)[rng.integers(len(same or cand))]
        x = load(os.path.join(self.dir, r['sample']))
        return x, int(r.get('pitch_keycenter', r.get('lokey', n)))

    def note(self, n, vel=1.0, rng=None):
        got = self.region(n, vel, rng)
        if got is None:
            return None
        x, center = got
        return pitch(x, n - center) * vel


# A real rock kit (Big Rusty Drums, CC0): close mics, loud layer, four round robins.
DRUM_KIT = {
    'kick': 'kick_24/kick/kick/k_vl14_rr*.flac',
    'snare': 'snare_14/center/top/sn_center_vl10_rr*.flac',
    'hat': 'hihat_14/cl/cl/ht_cl_vl6_rr*.flac',
    'hat-soft': 'hihat_14/cl/cl/ht_cl_vl3_rr*.flac',
    'crash': 'crash_17/cr/cl/cr_vl5_rr*.flac',
    'tom-hi': 'tom_15/center/cl/t15_vl7_rr*.flac',
    'tom-lo': 'tom_18/center/cl/t18_vl8_rr*.flac',
    'tom-floor': 'tom_22/center/cl/t22_vl6_rr*.flac',
    'ride': 'ride_22/rd/cl/rd_vl7_rr*.flac',
    'ride-bell': 'ride_22/bl/cl/rd_bl_vl3_rr*.flac',
    'hat-open': 'hihat_14/ho/cl/ht_ho_vl3_rr*.flac',
    'china': 'china_18/cn/cl/cn_vl4_rr*.flac',
    'rim': 'snare_14/sidestick/top/sn_ss_vl3_rr*.flac',
    'ghost': 'snare_14/center/top/sn_center_vl4_rr*.flac',
    'rimshot': 'snare_14/rimshot/top/sn_rims_vl5_rr*.flac',
}
_drum_cache = {}


def drum(kind, rng):
    """One hit of the rock kit: a random round robin of the close mic."""
    if kind not in _drum_cache:
        _drum_cache[kind] = [load(p) for p in sorted(glob.glob(os.path.join(src_dir(), 'big-rusty-drums', '_x', 'karoryfer.big-rusty-drums-main', 'Samples', DRUM_KIT[kind])))]
    return _drum_cache[kind][rng.integers(len(_drum_cache[kind]))]


_guitar = {}


def guitar():
    """A Fender electric guitar recorded direct (FSBS Direct, CC0): the raw
    pickup signal, note-level. It is played and amplified as whole parts by
    recipes/rig.py — never note by note — so the amp sees a performance."""
    if 'bridge' not in _guitar:
        _guitar['bridge'] = SfzInstrument(os.path.join(src_dir(), 'eguitar-fsbs-direct', '_x',
                                                       'EGuitarFSBS-direct SFZ+FLAC-20220911',
                                                       'EGuitarFSBS-direct bridge 20220911.sfz'))
    return _guitar['bridge']


def growl(name, start=0.0, length=None, semis=0.0):
    """A Grimm voice: only Monsters SFX Vol.1 growls (owner's pick: growls and snarls)."""
    assert 'Growl' in name, name
    x = load(os.path.join(src_dir(), MONSTERS, 'Monsters', name + '.mp3'))
    return pitch(cut(x, start, length, fade_out=0.08), semis)


def fire(start=0.0, length=None):
    return cut(load(clips(FIRE, 'fire-1.*')[0], trim=False), start, length, fade_in=0.02, fade_out=0.05)


def mix(parts, seconds=None, wet=0.12, decay=1.1, seed=0):
    """Lay [(clip, t, gain), ...] in the shared room; returns the finished clip."""
    end = max(t + len(x) / SR for x, t, _ in parts)
    m = Mix((seconds or end) + 1.2, seed)
    for x, t, g in parts:
        m.add(x, t, g)
    if wet:
        m.room(wet, decay)
    return m.out()


def rng(seed, salt=0):
    return np.random.default_rng(seed * 7919 + salt)

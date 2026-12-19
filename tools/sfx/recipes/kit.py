"""What every recipe module shares: pack names, the sampled instruments, small mixing helpers."""
import os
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
        }[name]
        _inst[name] = Instrument(spec[0], spec[1], octave_fix=spec[2], prefer=spec[3])
    return _inst[name]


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

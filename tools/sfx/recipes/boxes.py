"""Pack opening: the physical pack and card sounds, the jingle, the rarity accents."""
from fractions import Fraction

from scipy.signal import resample_poly

from .kit import (CASINO, PAPER, SR, Mix, Recipe, clip, clips, cut, load, lowpass, mix, np, os, rng,
                  src_dir, vsco)

# The OGA win-jingle (CC0) as 18 General MIDI renders of one tune. Its held B♭ chord
# lands 20 steps of 0.07 s after the first note (the files' lead silence is trimmed).
WJ_STEP = 0.07
FINAL_AT = 20 * WJ_STEP
BRASS = [('WinBrass', 0.55), ('WinStrings', 0.45), ('WinPizzicato', 0.6), ('WinGrandPiano', 0.5)]


def wj(name):
    return load(os.path.join(src_dir(), 'win-jingle', '_x', 'winjingle', name + '.wav'))


def layer(name, r, cents=6):
    """One part of the stack, detuned a few cents so the parts beat against each other like players."""
    c = r.uniform(-cents, cents)
    q = Fraction(2 ** (c / 1200)).limit_denominator(2000)
    return resample_poly(wj(name), q.denominator, q.numerator, axis=0).astype(np.float32)


def brass_stack(seed):
    """The owner's pick (brainstorm candidate `brass`): brass + strings + pizzicato + piano."""
    r = rng(seed, 100)
    m = Mix(5.0, seed)
    for name, g in BRASS:
        m.add(layer(name, r), 0.0, g, pan=r.uniform(-0.45, 0.45), human=0.01)
    m.buf = lowpass(m.buf, 7500)
    m.room(0.22, decay=1.1)
    return m.out()


def pack_open(seed):
    r = rng(seed)
    opens, takes = clips(CASINO, 'cards-pack-open-*'), clips(CASINO, 'cards-pack-take-out-*')
    o = load(opens[(seed - 1) % len(opens)])
    t = load(takes[(seed // 2) % len(takes)])
    return mix([(o, 0.0, 1.0), (lowpass(t, 6000), 0.16 + r.uniform(0, 0.05), 0.45)], wet=0.08)


def paper_rustle(seed):
    x = clip(PAPER, 'Paper Sound - *', seed - 1)
    x = lowpass(cut(x, 0.0, 0.7, fade_out=0.25), 5000)
    return mix([(x, 0.0, 1.0)], wet=0.06)


def card_place(seed):
    return mix([(clip(CASINO, 'card-place-*', seed - 1), 0.0, 1.0)], wet=0.1)


def card_flick(seed):
    x = cut(clip(CASINO, 'card-slide-*', (seed - 1) * 2), 0.0, 0.16, fade_out=0.06)
    return mix([(x, 0.0, 1.0)], wet=0.05)


# Accents: the jingle ends on B♭ major. Cello root B♭2 (46), horn B♭3 D4 F4 (58 62 65).
ACCENTS = {
    'accent-rare': [('horn', 65, 0.0, 0.8)],
    'accent-very-rare': [('horn', 62, 0.0, 0.7), ('horn', 65, 0.01, 0.7)],
    'accent-legendary': [('cello', 46, 0.0, 0.9), ('horn', 58, 0.0, 0.6), ('horn', 62, 0.01, 0.6),
                         ('horn', 65, 0.015, 0.6)],
    # Collector: the legendary chord, then one high B♭4 horn note answering it.
    'accent-collector': [('cello', 46, 0.0, 0.9), ('horn', 58, 0.0, 0.6), ('horn', 62, 0.01, 0.6),
                         ('horn', 65, 0.015, 0.6), ('horn', 70, 0.16, 0.55)],
}


def accent(notes):
    def build(seed):
        m = Mix(4.0, seed)
        pans = np.linspace(-0.3, 0.3, len(notes))
        for (inst, n, t, vel), pan in zip(notes, pans):
            m.play(vsco(inst), n, t, vel, pan=pan, human=0.004)
        m.room(0.22, decay=1.1)
        return m.out()
    return build


RECIPES = [
    Recipe('pack-open', 'boxes', 'combat', 4, False, pack_open, 'real pack tear + card pulled out'),
    Recipe('paper-rustle', 'boxes', 'ui', 4, False, paper_rustle, 'paper under the shake'),
    Recipe('card-place', 'boxes', 'combat', 4, False, card_place, 'card slapped down as it lands'),
    Recipe('card-flick', 'boxes', 'ui', 5, False, card_flick, 'one card flipping in a batch'),
    Recipe('jingle', 'boxes', 'jingle', 3, True, brass_stack, 'win-jingle restacked: brass + strings + pizz + piano'),
] + [Recipe(id, 'boxes', 'accent', 3, True, accent(notes), 'on the jingle\'s final chord')
     for id, notes in ACCENTS.items()]

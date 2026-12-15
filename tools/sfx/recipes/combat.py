"""Combat, shared by the dungeon, the arena and the duel. Physical: weapons, leather, cloth, fire, growls."""
from .kit import (CASINO, MEDIEVAL, MELEE, MW, RPG, SHIELD, STEPS, SWISH, Recipe, clip, clips, cut, env, fire,
                  growl, highpass, hits, load, lowpass, mix, pitch, rng)
from .boxes import FINAL_AT, brass_stack

SNARLS = ['Monster_Growl3', 'Monster_Growl7', 'Monster_Growl12', 'Monster_FrothyGrowl', 'Monster_Growl19']
GROWLS = ['Monster_Growl1', 'Monster_Growl5', 'Monster_Growl9', 'Monster_Growl14', 'Monster_Growl22']
LONG = ['Monster_LongGrowl1', 'Monster_LongGrowl2', 'Monster_LongGrowl3', 'Monster_LongGrowl4', 'Leviathan_Growl1']


def strike(i):
    """One weapon impact sliced out of the medieval recordings (several strikes per file)."""
    files = [f for f in clips(MEDIEVAL, '*.wav') if 'Mace' in f or 'Haft' in f]
    return hits(load(files[(i * 5) % len(files)]), length=0.45)[0]


def blade(i):
    files = [f for f in clips(MEDIEVAL, '*Blade on Blade*.wav')]
    return hits(load(files[(i * 3) % len(files)]), length=0.6)[0]


def slash(seed):
    x = clip(SWISH, 'swish-*.wav', (seed - 1) * 3)
    return mix([(cut(x, 0.0, 0.4, fade_out=0.08), 0.0, 1.0)], wet=0.06)


def hit(seed):
    r = rng(seed)
    body = strike(seed)
    wood = clip(MW, 'wood_hit_*', seed)
    snarl = growl(GROWLS[(seed - 1) % len(GROWLS)], 0.05, 0.22, r.uniform(-2, 2))
    return mix([(body, 0.0, 1.0), (lowpass(wood, 4000), 0.0, 0.35), (snarl, 0.03, 0.45)], wet=0.1)


def hurt(seed):
    thud = clip(SHIELD, 'impact.*', seed * 2)
    leather = clip(RPG, 'dropLeather*', 0) if seed % 2 else clip(RPG, 'handleSmallLeather*', seed)
    return mix([(lowpass(thud, 3500), 0.0, 1.0), (leather, 0.01, 0.6)], wet=0.08)


def roll(seed):
    cloth = clip(RPG, 'cloth*', seed - 1)
    scuff = clip(STEPS, 'step_cloth*', seed)
    return mix([(cut(cloth, 0.0, 0.4, fade_out=0.1), 0.0, 1.0), (scuff, 0.18, 0.6)], wet=0.06)


def sem(seed):
    """Semblance, physical (owner's pick): a heavy whoosh, a metal ring, a burst of fire."""
    r = rng(seed)
    whoosh = pitch(clip(SWISH, 'swish-*.wav', seed * 2), -5)
    ring = clip(MW, 'metal_hit_*', seed - 1)
    burst = env(fire(r.uniform(0, 1.6), 0.7), [(0, 0.2), (0.05, 1.0), (0.7, 0.0)])
    return mix([(whoosh, 0.0, 1.0), (ring, 0.12, 0.5), (burst, 0.1, 0.9)], wet=0.14)


def heal(seed):
    """Soft and physical: cloth, and a low warm swell of fire (my call; to audition)."""
    r = rng(seed)
    cloth = clip(RPG, 'cloth*', seed + 1)
    warm = env(lowpass(fire(r.uniform(0, 1.8), 0.9), 1200), [(0, 0.0), (0.35, 1.0), (0.9, 0.0)])
    return mix([(cut(cloth, 0.0, 0.4, fade_out=0.1), 0.0, 0.7), (warm, 0.0, 1.0)], wet=0.12)


def down(seed):
    drop = clip(RPG, 'dropLeather*', 0)
    low = lowpass(pitch(clip(MW, 'wood_slam_*', seed - 1), -4), 2500)
    return mix([(low, 0.0, 1.0), (drop, 0.02, 0.8)], wet=0.12)


def boom(seed):
    r = rng(seed)
    heavy = pitch(clip(MW, 'metal_slam_*', 0) if seed == 1 else clip(MW, 'wood_slam_*', seed), -3)
    burst = env(fire(r.uniform(0, 1.6), 0.8), [(0, 1.0), (0.8, 0.0)])
    return mix([(heavy, 0.0, 1.0), (burst, 0.0, 0.8)], wet=0.14)


def clash(seed):
    return mix([(blade(seed), 0.0, 1.0)], wet=0.12)


def snarl(seed):
    r = rng(seed)
    return mix([(growl(SNARLS[seed - 1], 0.0, 0.9, r.uniform(-3, 2)), 0.0, 1.0)], wet=0.1)


def grimm_death(seed):
    """A growl pitched down, fading into a soft hiss as the Grimm dissolves into black mist."""
    r = rng(seed)
    g = env(growl(GROWLS[seed - 1], 0.0, 0.8, -5), [(0, 1.0), (0.8, 0.0)])
    hiss = env(highpass(fire(r.uniform(0, 1.5), 1.2), 3000), [(0, 0.0), (0.3, 1.0), (1.2, 0.0)])
    return mix([(g, 0.0, 1.0), (hiss, 0.35, 0.5)], wet=0.12)


def boss_enter(seed):
    return mix([(growl(LONG[seed - 1], 0.0, 2.2, -3), 0.0, 1.0)], wet=0.16)


def coins(seed):
    x = clip(RPG, 'handleCoins*', seed - 1)
    return mix([(pitch(x, [0, 0, 1][seed - 1]), 0.0, 1.0)], wet=0.06)


def chips(seed):
    return mix([(clip(CASINO, 'chips-collide-*', seed - 1), 0.0, 1.0)], wet=0.06)


def victory(seed):
    """Only the brass stack's final chord: the one other musical moment (my call)."""
    x = brass_stack(seed)
    from .kit import SR
    return cut(x, FINAL_AT - 0.02, None, fade_in=0.01, fade_out=0.3)


def defeat(seed):
    r = rng(seed)
    low = lowpass(pitch(clip(MW, 'wood_slam_*', seed + 1), -5), 2000)
    g = env(growl(LONG[seed + 1], 0.0, 1.6, -6 + r.uniform(-1, 1)), [(0, 0.0), (0.1, 1.0), (1.6, 0.0)])
    return mix([(low, 0.0, 1.0), (clip(RPG, 'dropLeather*', 0), 0.02, 0.7), (g, 0.25, 0.8)], wet=0.16)


RECIPES = [
    Recipe('slash', 'combat', 'combat', 5, False, slash, 'swish'),
    Recipe('hit', 'combat', 'combat', 5, False, hit, 'weapon impact + clipped Grimm growl'),
    Recipe('hurt', 'combat', 'combat', 4, False, hurt, 'blunt impact + leather thud'),
    Recipe('roll', 'combat', 'combat', 4, False, roll, 'cloth/leather swish + scuff'),
    Recipe('sem', 'combat', 'combat', 4, False, sem, 'physical Semblance: whoosh + metal ring + fire'),
    Recipe('heal', 'combat', 'combat', 3, False, heal, 'MY CALL: cloth + low warm fire swell'),
    Recipe('down', 'combat', 'combat', 3, False, down, 'heavy body drop'),
    Recipe('boom', 'combat', 'combat', 4, False, boom, 'heavy impact + fire burst'),
    Recipe('clash', 'combat', 'combat', 5, False, clash, 'duel: metal-on-metal weapons'),
    Recipe('snarl', 'combat', 'grimm', 5, False, snarl, 'Grimm snarl as a telegraph appears'),
    Recipe('grimm-death', 'combat', 'grimm', 4, False, grimm_death, 'growl down into a hiss'),
    Recipe('boss-enter', 'combat', 'grimm', 3, False, boss_enter, 'long low growl'),
    Recipe('coins', 'combat', 'ui', 3, False, coins, 'Liens picked up'),
    Recipe('chips', 'combat', 'ui', 4, False, chips, 'box picked up: ceramic clink'),
    Recipe('victory', 'combat', 'jingle', 2, True, victory, 'MY CALL: the brass stack\'s final chord'),
    Recipe('defeat', 'combat', 'combat', 2, False, defeat, 'MY CALL: heavy drop + low growl, no music'),
]

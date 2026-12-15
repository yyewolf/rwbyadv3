"""The dungeon: torch fire, armoured footsteps, doors, the treasure latch, the secret creak."""
from .kit import MW, RPG, SR, STEPS, Recipe, clip, clips, cut, fire, load, lowpass, mix, np, rng

LOOP_S = 10.0


def fire_loop(seed):
    """≥ 8 s of torch fire built from overlapping slices of the one recording, looping seamlessly."""
    r = rng(seed)
    src = load(clips('fire-crackling', 'fire-1.*')[0], trim=False)
    grain, n = 1.2, int(LOOP_S * SR)
    xf = int(0.4 * SR)
    out = np.zeros((n + xf, 2), np.float32)
    t = 0
    while t < n + xf:
        a = r.uniform(0, len(src) / SR - grain)
        g = cut(src, a, grain, fade_in=0.4, fade_out=0.4)
        end = min(len(out), t + len(g))
        out[t:end] += g[:end - t]
        t += int((grain - 0.4) * SR)
    # Equal-power crossfade of the overhang into the start: the last sample flows into the first.
    k = np.linspace(0, np.pi / 2, xf)[:, None]
    head = out[:xf] * np.sin(k) + out[n:n + xf] * np.cos(k)
    out = np.concatenate([head, out[xf:n]])
    return lowpass(out, 6000)


def step(seed):
    leather = clip(STEPS, 'step_lth*', seed - 1)
    metal = clip(STEPS, 'step_metal*', seed)
    return mix([(leather, 0.0, 1.0), (metal, 0.0, 0.35)], wet=0.08)


def door(seed):
    x = [clip(RPG, 'doorOpen_*', 0), clip(RPG, 'doorOpen_*', 1), clip(MW, 'door_open_*', 0)][seed - 1]
    return mix([(cut(x, 0.0, 0.9, fade_out=0.25), 0.0, 1.0)], wet=0.14)


def latch(seed):
    x = [clip(RPG, 'metalLatch*', 0), clip(MW, 'lock_open_*', 0), clip(RPG, 'metalClick*', 0)][seed - 1]
    return mix([(x, 0.0, 1.0)], wet=0.1)


def creak(seed):
    c = clip(RPG, 'creak*', seed - 1)
    scrape = lowpass(clip(MW, 'wood_squeak_*', seed), 3000)
    return mix([(c, 0.0, 1.0), (scrape, 0.1, 0.5)], wet=0.14)


RECIPES = [
    Recipe('fire-loop', 'dungeon', 'loop', 1, True, fire_loop, 'torch fire, very low, loops'),
    Recipe('step', 'dungeon', 'ui', 4, False, step, 'leather + armour footstep'),
    Recipe('door', 'dungeon', 'ui', 3, False, door, 'door open on room change'),
    Recipe('latch', 'dungeon', 'ui', 3, False, latch, 'treasure room / doors unlock'),
    Recipe('creak', 'dungeon', 'ui', 3, False, creak, 'secret room found'),
]

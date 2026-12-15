"""Interface sounds: a real switch for clicks, a real card for the duel's reveal."""
from .kit import CASINO, UI, Recipe, clip, cut, mix


def click(seed):
    # The kept switch recordings, a few apart so the variants differ in material.
    x = cut(clip(UI, 'switch*.wav', (seed - 1) * 7), 0.0, 0.12, fade_out=0.03)
    return mix([(x, 0.0, 1.0)], wet=0.04)


def card_flip(seed):
    fan = clip(CASINO, 'card-fan-*', seed - 1)
    slide = cut(clip(CASINO, 'card-slide-*', seed + 2), 0.0, 0.18, fade_out=0.06)
    return mix([(slide, 0.0, 0.7), (cut(fan, 0.0, 0.35, fade_out=0.1), 0.05, 0.8)], wet=0.06)


RECIPES = [
    Recipe('click', 'ui', 'ui', 4, False, click, 'UI switch'),
    Recipe('card-flip', 'ui', 'ui', 4, False, card_flip, 'duel: both picks turned over'),
]

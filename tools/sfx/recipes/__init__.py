"""Every sound the game ships, by group. Ids must match www/src/lib/sound/ids.ts."""
from . import boxes, combat, dungeon, music, ui

RECIPES = boxes.RECIPES + ui.RECIPES + combat.RECIPES + dungeon.RECIPES + music.RECIPES

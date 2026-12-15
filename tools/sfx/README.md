# Sound pipeline

Offline tools that render the game's sound set. See
`docs/superpowers/specs/2026-12-15-game-sound-design.md`.

`brainstorm/` holds the scripts from the 2026-12-15 brainstorming, kept as the
reference the pipeline is built from:

- The pack jingle the owner picked is `STACKS['brass']` in `brainstorm/stacks.py`:
  the CC0 OGA win-jingle restacked as brass + strings + pizzicato + piano, each part
  detuned ±6 cents, low-passed at 7.5 kHz, in one shared room.
- Every VSCO-2 CE sample except the harp is named one octave below the pitch it
  sounds: load those with `octave_fix=1`.
- The scripts expect the sources under `~/.cache/rwbyadv3-sfx/` (outside git).

Rendered files never go in this repo: Monsters SFX Vol.1 forbids redistribution, and
every rendered sound lives in the private `media/sfx` submodule.

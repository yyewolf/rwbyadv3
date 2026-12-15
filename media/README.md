# media

`media/sfx` is a **private** submodule (`yyewolf/rwbyadv3-sfx`) holding the game's rendered
sound set. It's private because one source, Monsters SFX Vol.1, may be used in the game but
not redistributed, and this repo is public.

The binary embeds whatever is here and serves `media/sfx` at `/cdn/sfx/`. Without access to
the submodule the build still works; the game is just silent.

The files are made by `tools/sfx` (`task sfx`): see `tools/sfx/README.md`.

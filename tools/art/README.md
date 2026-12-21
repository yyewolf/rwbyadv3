# Card art

Gives every card's art one look: cut out, framed by one rule, graded toward
one target. The output is one transparent cutout per card; where the art is
shown paints the tier light behind it (`GameCard` `cutout` and
`img.ra-cutout` on the web, `cards.Portrait` in Discord), so one image
serves every rarity.

```sh
cd tools/art
uv venv .venv --python 3.12 && VIRTUAL_ENV=.venv uv pip install -r requirements.txt
.venv/bin/python normalize.py            # every card
.venv/bin/python normalize.py ruby zwei  # some cards
```

- Sources live in the data repo: `cards/art/<id>.png`, one per card and
  variant (`cards/art/ruby/summer.png`). The script writes
  `cards/img/<id>/battle.png` (512px) and `icon.webp` (128px) from them.
  To change a card's art, replace its source and rerun the script for it.
- New cards: drop the picture in `cards/art/` (a full scene is fine), run
  the script, check the result in `/activity/card-art-preview/`.
- Segmentation is cached in `~/.cache/rwbyadv3-art` (`ART_CACHE` overrides
  it), keyed by the source's hash and the card's model override: a new
  source or model cuts it again; framing and grade changes take seconds.
- Faces are found with nagadomi's anime face cascade (downloaded on first
  run). A hit off the figure, low on it or at its side is ignored and the
  card falls back to an upper body crop. Specks apart from the figure do
  not count toward its framing.
- Crops never go tighter than the source portrait (0.9 of the figure's
  width, 0.8 of its height) and widen until the shoulders and arms on screen
  fit. Variants (event editions) are full figures framed down to the hips,
  so the outfit shows.
- Per card fixes live in `overrides.json`:
  - `face`: `[x, y, w, h]` in source pixels, brow to chin.
  - `framing: "whole"`: show the whole figure (chibi art, pets).
  - `model`: a rembg model, or a list of models whose masks are merged when
    each drops a different part. `birefnet-general-lite` is the strongest;
    it needs about 7 GB of RAM and 8 s a card.
  - `keep_box`: `[x0, y0, x1, y1]`, drops everything outside (bystanders).
    `keep_poly`: `[[x, y], ...]` does the same along a polygon, when the
    bystander stands right behind an arm (velvet-scarlatina).
  - `zoom`, `nudge`: scale the crop, move it up by a share of its side.
  - `outfit: false`: frame a variant like a base card.
- `rembg` downloads its models on first use (about 350 MB for the two
  defaults, 200 MB more for BiRefNet).
- Most sources top out at 400px tall, so their crops are upscaled to 512.
  Sharper output needs better sources, not this script.

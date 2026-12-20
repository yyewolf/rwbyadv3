# Brand mark

The RWBY Adventures mark: a tilted card with a rose on its face, trailing rose petals.

| File | Use |
|---|---|
| `avatar.svg` | Card and rose. Source for the bot avatar and app icons. |
| `avatar-1024.png` | Discord bot avatar and Developer Portal app icon. |
| `rose.svg` | Rose alone. Source for the favicon. |

Site icons in `www/static`: `favicon.svg` (rose, rounded corners), `favicon.png` (48 px rose), `apple-touch-icon.png` (180 px card and rose).

The rwbyadventures.com landing page in the infra repo (`flux/apps/rwbyadv3-site/cm/site`) carries copies: `favicon.svg`, `favicon-32.png` (32 px rose), `apple-touch-icon.png`, and `avatar.svg` inlined in `index.html` with rounded corners. Update them with any re-export.

## Editing

`www/src/lib/brand/Mark.svelte` is the source. It draws with `--ra-*` tokens, so the files here are exports with the token colors resolved. `/brand-preview/` on the dev server shows both variants at Discord and favicon sizes.

To re-export after a change:

1. Run `npm run dev -w www` and open `/brand-preview/`.
2. For each variant, clone the large `.square svg`, replace every `var(...)` fill, stroke and stop color with its computed value, rename the gradient id to `bg`, drop `width` and `height`, and save it here as `avatar.svg` or `rose.svg`.
3. Render the PNGs:

```sh
sed 's#<rect width="100" height="100"#<rect width="100" height="100" rx="16"#' design/brand/rose.svg > www/static/favicon.svg
rsvg-convert -w 1024 -h 1024 design/brand/avatar.svg -o design/brand/avatar-1024.png
rsvg-convert -w 48 -h 48 www/static/favicon.svg -o www/static/favicon.png
rsvg-convert -w 180 -h 180 design/brand/avatar.svg -o www/static/apple-touch-icon.png
```

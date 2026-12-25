# RWBY Design System

A standalone, reusable design kit for RWBY Adventures web surfaces: design tokens, CSS primitives, Svelte 5 components and a static style guide, packaged as `@rwby/design-core` so any page feels like a continuation of the game. It carries the four aesthetic anchors — **collector warmth, dungeon-canvas atmosphere, bot familiarity, and the RWBY four-color identity** (Red / White / Black / Yellow). Dark-first by design: unique, not pompous, not minimalist.

## Repository layout

```
rwbyadv3/
├── package.json               # npm workspaces: www, design/core, design/docs
└── design/
    ├── core/                  # @rwby/design-core — Svelte 5, consumed from source
    │   ├── css/tokens.css         # Tailwind 4 @theme block + :root var fallbacks
    │   ├── css/primitives.css     # focus states, panel textures, scrollbars, keyframes
    │   ├── css/fonts.css          # @font-face rules for the self-hosted fonts
    │   ├── fonts/                 # self-hosted woff2, SIL OFL (license: fonts/OFL.txt)
    │   └── src/lib/               # 13 Svelte 5 components + toast store + helpers
    ├── docs/                  # @rwby/docs — SvelteKit style guide consuming core
    │   └── src/routes/        # /, /foundations/{color,type,motion}, /components,
    │                          # /patterns, /kitchen-sink
    └── spec/                  # design spec and implementation plan
```

## Quickstart (consumers)

Prerequisites: Node >= 22. The kit lives in the rwbyadv3 monorepo as an npm workspace: a workspace package adds `"@rwby/design-core": "*"` to its dependencies and `npm install` at the repo root links it. The package exports its Svelte/TS sources directly (no build step), so changes show up live in a consumer's dev server. Then import the stylesheets in your global CSS — the `@theme` block merges with Tailwind 4, so utilities like `bg-rarity-legendary` and `font-display` are generated automatically:

```css
@import 'tailwindcss';
@import '@rwby/design-core/tokens.css';
@import '@rwby/design-core/primitives.css';
```

`tokens.css` also registers the component sources with Tailwind (`@source`), so the utilities the components use are generated without any extra configuration in your project. Without it, Tailwind skips `node_modules` and the components render unstyled.

`primitives.css` pulls in `css/fonts.css` for the self-hosted webfonts. Components and helpers are all exported from the package root:

```svelte
<script lang="ts">
	import {
		Panel,
		GameCard,
		RarityBadge,
		LienAmount,
		Button,
		tierToken
	} from '@rwby/design-core';
</script>

<Panel variant="stone" rarity={4}>
	<RarityBadge rarity={4} />
	<LienAmount amount={12500} size="lg" />
	<Button onclick={() => {}}>Purchase</Button>
</Panel>
```

## Integration in `www/`

- `www/package.json` depends on `@rwby/design-core` (workspace link).
- `www/src/app.css` imports `tailwindcss`, then `@rwby/design-core/tokens.css`,
  then `@rwby/design-core/primitives.css`. Basecoat is gone; every page and
  Activity screen styles itself from the `--ra-*` tokens.
- Canvas code (the dungeon and arena renderers) can't read CSS variables, so it
  takes colors from `palette` (with `mix` and `alpha` for shades and
  translucency) and font stacks from `fonts`; call `loadCanvasFonts()` when a
  canvas screen mounts so its text doesn't draw in the fallback face. Both
  mirror `tokens.css`, and `tests/palette.test.ts` fails if they drift.
- `www/src/app.css` also imports `@rwby/design-core/fonts.css`, which serves
  the vendored faces from the app's own origin (the Discord Activity iframe
  can't load Google Fonts).
- `www/src/lib/card.ts` `rarityToColor()` / `getCardRarityName()` delegate to
  `tierToken()` / `tierName()` (same tier order 0–5). `rarityToColor` returns a
  `var(--ra-rarity-*)` string, so use it in `style=`, not in SVG presentation
  attributes like `fill=`.
- www keeps GSAP; use `motion.ts` exports to stay in the kit's motion language
- Navigation: `TopNav` is the site header (brand, links, actions; the links
  fold into a drop down menu below `collapse`, md by default), `NavBar` the
  section bar under it (sideways scrolling with edge fades, or a sidebar with
  `orientation="vertical"`/`"responsive"`). Both take `path` and light the
  longest matching `NavItem` (`activeNavHref` in `nav.ts`). Public www pages
  wear `www/src/lib/site/SiteHeader.svelte`, which wraps `TopNav` with the
  site links; `Button href` renders a link styled as a button.

## Fonts

Three font families are vendored from Google Fonts, self-hosted in `design/core/fonts/`, and licensed under the **SIL Open Font License 1.1**:

- **Chakra Petch** (600, 700) — display face for headings and labels
- **Sora** (400, 600) — body face
- **JetBrains Mono** (500) — mono face for numbers, code and IDs

The full license text is reproduced in [`design/core/fonts/OFL.txt`](design/core/fonts/OFL.txt), which also carries each family's upstream copyright notice. The `@font-face` rules live in `css/fonts.css` and map onto the `--ra-font-display` / `--ra-font-body` / `--ra-font-mono` tokens (aliased as `--font-*` for Tailwind).

## Development

From the rwbyadv3 repo root:

```bash
npm install
npm run design:dev     # style guide dev server
npm run design:build   # static style guide build (design/docs/build)
npm run check          # svelte-check in design/core, design/docs and www
npm test               # vitest suite in design/core
```

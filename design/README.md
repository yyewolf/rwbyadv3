# RWBY Design System

A standalone, reusable design kit for RWBY Adventures web surfaces: design tokens, CSS primitives, Svelte 5 components and a static style guide, packaged as `@rwby/design-core` so any page feels like a continuation of the game. It carries the four aesthetic anchors — **collector warmth, dungeon-canvas atmosphere, bot familiarity, and the RWBY four-color identity** (Red / White / Black / Yellow). Dark-first by design: unique, not pompous, not minimalist.

## Repository layout

```
rwby-design-system/
├── package.json               # npm workspaces, private
├── packages/core/             # @rwby/design-core — Vite lib build, Svelte 5
│   ├── css/tokens.css         # Tailwind 4 @theme block + :root var fallbacks
│   ├── css/primitives.css     # focus states, panel textures, scrollbars, keyframes
│   ├── css/fonts.css          # @font-face rules for the self-hosted fonts
│   ├── fonts/                 # self-hosted woff2, SIL OFL (license: fonts/OFL.txt)
│   └── src/lib/               # 13 Svelte 5 components + toast store + helpers
└── apps/docs/                 # SvelteKit style guide consuming core as a workspace dep
    └── src/routes/            # /, /foundations/{color,type,motion}, /components,
                               # /patterns, /kitchen-sink
```

## Quickstart (consumers)

Prerequisites: Node >= 22. Add `@rwby/design-core` to your project as a git dependency pointing at this repository (workspace path `packages/core`), or link it locally with `npm link` during development. Then import the stylesheets in your global CSS — the `@theme` block merges with Tailwind 4, so utilities like `bg-rarity-legendary` and `font-display` are generated automatically:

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

## Handoff contract (spec §10, for the rwbyadv3 implementing agent)

- Install: add `@rwby/design-core` to `www/package.json` as a git dependency
  pointing at this repository (URL finalized when a remote is added; workspace
  path `packages/core`), or a local `npm link` during development
- Import order in `www/src/app.css`:
  `@import 'tailwindcss';` then `@import '@rwby/design-core/tokens.css';`
  then `@import '@rwby/design-core/primitives.css';` — @theme merges, basecoat
  may be dropped progressively
- Mapping: replace `www/src/lib/card.ts` `rarityToColor()` internals with
  `tierToken(rarity)` from the kit (behavior-compatible: same tier order 0–5)
- Migration order suggestion: landing → market → trade → dungeons shell
- www keeps GSAP; use `motion.ts` exports to stay in the kit's motion language

## Fonts

Three font families are vendored from Google Fonts, self-hosted in `packages/core/fonts/`, and licensed under the **SIL Open Font License 1.1**:

- **Chakra Petch** (600, 700) — display face for headings and labels
- **Sora** (400, 600) — body face
- **JetBrains Mono** (500) — mono face for numbers, code and IDs

The full license text is reproduced in [`packages/core/fonts/OFL.txt`](packages/core/fonts/OFL.txt), which also carries each family's upstream copyright notice. The `@font-face` rules live in `css/fonts.css` and map onto the `--ra-font-display` / `--ra-font-body` / `--ra-font-mono` tokens (aliased as `--font-*` for Tailwind).

## Development

```bash
npm install
npm run build   # svelte-package for packages/core, then the static docs build
npm run check   # svelte-check in both workspaces
npm run test    # vitest suite in packages/core
```

# RWBY Design System — Design Spec

Date: 2026-12-12
Status: approved in chat, pending spec review
Owner: rwby-design-system (standalone repo)

## 1. Context

RWBY Adventures has three iterations. v1 is the original Discord bot (Go): card
collection with rarity tiers, Grimm hunting, dungeons, market, trades. Its visual
DNA lives in generated game assets and Discord embeds, not in any web stylesheet:

- Character rarity tiers (Common → Collector) with canonical colors
  `#808080 / #7CFC00 / #87CEEB / #BA55D3 / #FFD700 / #FF0000`
- Grimm rarity tiers (Normal → Bloody) with canonical colors
  `#808080 / #285300 / #00008B / #B22222 / #800080 / #121212`
- Dungeon mini-game on a deep purple canvas (`#392258`), tile grids, RWBY gods
  win/lose screens, Ambrosius dialogs
- Lien currency rendered as `Ⱡ`
- RWBY itself is a four-color pun: Red / White / Black / Yellow

v3's web (`www/` in rwbyadv3) is SvelteKit 5 + Tailwind 4 + basecoat-css + GSAP.
Its current styling is generic Tailwind slate/indigo/red — no game identity.

## 2. Goal

A standalone, reusable design system at `~/workspace/rwby-design-system` whose
tokens, primitives, and components make any RWBY Adventures web surface feel like
a continuation of the game: collector warmth, dungeon-canvas atmosphere, bot
familiarity, RWBY four-color identity.

Explicitly requested feel: **unique, not pompous, not minimalist.**

## 3. Non-goals

- Migrating `www/` onto the kit in this delivery (a separate agent integrates it
  afterwards; Section 10 is the handoff contract)
- npm registry publishing (consumed as a workspace or git dependency)
- Light mode as the primary experience (dark-first; light mode is out of scope
  for v1 of the kit)
- Native mobile, other games' theming, icon-font systems

## 4. Repository architecture

```
rwby-design-system/
├── package.json               # npm workspaces, private
├── packages/core/             # @rwby/design-core — Vite lib build, Svelte 5
│   ├── tokens.css             # Tailwind 4 @theme block + :root var fallbacks
│   ├── primitives.css         # focus states, panel textures, scrollbars, keyframes
│   ├── fonts/                 # self-hosted woff2, SIL OFL
│   └── src/lib/               # Svelte 5 components + helpers
└── apps/docs/                 # SvelteKit style guide, imports core as workspace dep
```

Dual consumption contract:

- Tailwind 4 consumers: `@import 'tailwindcss'; @import '@rwby/design-core/tokens.css';`
  — the `@theme` block merges, so utilities like `bg-rarity-legendary` and
  `font-display` are generated automatically.
- Framework-agnostic consumers (e.g. the old Vue fronts): tokens are plain
  `var(--ra-…)` custom properties usable with zero Tailwind.

No runtime JavaScript is required to consume tokens. Components require Svelte 5.

## 5. Color foundations

All colors are dark-first, defined as CSS custom properties AND Tailwind `@theme`
entries. Namespacing: `--ra-` prefix (RWBY Adventures).

### 5.1 Dungeon canvas (purple ramp, derived from the game's #392258)

| Token | Value | Role |
|---|---|---|
| `--ra-canvas-0` | `#120A1C` | page background (deepest) |
| `--ra-canvas-1` | `#1B1029` | base surface |
| `--ra-canvas-2` | `#241539` | raised panel |
| `--ra-canvas-3` | `#2E1C49` | hover/pressed |
| `--ra-canvas-4` | `#392258` | borders, active elements (the game's original) |
| `--ra-canvas-5` | `#4A2E73` | highlight |
| `--ra-canvas-6` | `#5D3B92` | strong accents, glows |

### 5.2 Ink (text on dark)

| Token | Value |
|---|---|
| `--ra-ink-hi` | `#F2ECFA` |
| `--ra-ink` | `#CFC3E0` |
| `--ra-ink-lo` | `#9C8FB5` |
| `--ra-ink-faint` | `#6E6288` |

### 5.3 Torchlight (interactive accent)

| Token | Value |
|---|---|
| `--ra-torch-dim` | `#A86F1D` |
| `--ra-torch` | `#F2A93B` |
| `--ra-torch-bright` | `#FFC55C` |

### 5.4 Character rarity scale

Each tier: `dim` (backgrounds/tints), `core` (the game's canonical hue),
`bright` (text on dark). Core values are the game's exact embed colors — player
recognition wins over palette smoothing.

| Tier | dim | core | bright |
|---|---|---|---|
| common | `#5C5C66` | `#808080` | `#B4B4BF` |
| uncommon | `#4FA80A` | `#7CFC00` | `#A8FF57` |
| rare | `#4C93B8` | `#87CEEB` | `#B4E3F7` |
| very-rare | `#9A4FC2` | `#BA55D3` | `#D18BE8` |
| legendary | `#C7A414` | `#FFD700` | `#FFE566` |
| collector | `#C22A2A` | `#FF0000` | `#FF6666` |

Token pattern: `--ra-rarity-common-dim`, `--ra-rarity-common`,
`--ra-rarity-common-bright`, etc. Utilities: `bg-rarity-legendary`,
`text-rarity-collector-bright`, `border-rarity-rare`.

### 5.5 Grimm rarity scale

| Tier | dim | core | bright |
|---|---|---|---|
| normal | `#5C5C66` | `#808080` | `#B4B4BF` |
| abnormal | `#1E4A14` | `#285300` | `#4C9E1F` |
| sparse | `#1B1B8B` | `#00008B` | `#3D3DE0` |
| freaky | `#8E1D1D` | `#B22222` | `#E04A4A` |
| mysterious | `#5C1578` | `#800080` | `#B84DD8` |
| bloody | `#0A0A0A` | `#121212` | `#3A1F1F` |

Token pattern: `--ra-grimm-abnormal` etc. Bloody tier is near-invisible on the
purple canvas by design; its *treatment* (frame, glow) carries the identity —
see 5.7.

### 5.6 RWBY four-color

Working section/accent identities (e.g. market = yellow, dungeons = red).
Subordinate to rarity: when a rarity and a team color appear together, rarity
wins.

| Token | Value |
|---|---|
| `--ra-team-red` | `#E3374A` |
| `--ra-team-white` | `#F5F3F7` |
| `--ra-team-black` | `#121016` |
| `--ra-team-yellow` | `#F5C542` |

### 5.7 Rarity treatment tokens

Beyond color, each tier defines *treatment* tokens consumed by GameCard,
RarityBadge, Panel:

- `--ra-rarity-<tier>-glow`: box-shadow color/spread recipe
- `--ra-rarity-<tier>-frame`: border gradient recipe (e.g. collector gets a
  red→gold sweep; legendary gets a gold pulse on hover)
- holo treatment: shimmer overlay reserved for legendary and collector tiers,
  and any card flagged `holo`

### 5.8 Semantic layer

Pages never hardcode a ramp step:

`--ra-surface`, `--ra-surface-raised`, `--ra-ink`, `--ra-line`,
`--ra-link` (= torch), `--ra-danger`, `--ra-success`. These alias the ramps and
are the only names page code should reference for non-rarity UI.

## 6. Typography

All fonts self-hosted woff2, SIL OFL licensed.

| Face | Role | Weights |
|---|---|---|
| Chakra Petch | display/HUD: headings, buttons, labels, badges | 600, 700 |
| Sora | body: paragraphs, descriptions, forms | 400, 600 |
| JetBrains Mono | stats: prices, IV%, numbers | 500 |

Type scale (rem): 0.75 / 0.875 / 1 / 1.125 / 1.375 / 1.75 / 2.25 / 3.
Font stacks exposed as `--ra-font-display`, `--ra-font-body`, `--ra-font-mono`
(and `font-display`/`font-body`/`font-mono` Tailwind utilities).

## 7. Shape, texture, motion

**Radius:** `--ra-radius-sm: 6px`, `--ra-radius-md: 10px`, `--ra-radius-lg: 16px`.

**Texture:** panels carry a subtle stone feel via layered CSS gradients
(`.ra-panel-stone` recipe in primitives.css) — no image assets, GPU-cheap.
1px rarity-lit borders on interactive containers.

**Motion language:** snappy arcade.

- Interactions: 150–350 ms, `--ra-ease-out: cubic-bezier(0.22, 1, 0.36, 1)`
- Legendary/pack moments: `--ra-ease-spring: cubic-bezier(0.34, 1.56, 0.64, 1)`
- Keyframes shipped: `holo-shimmer`, `glow-pulse`, `tile-step`
- `src/lib/motion.ts` exports matching GSAP easings (power2.out default,
  back.out(1.4) for legendary moments) since www already uses GSAP

## 8. Component inventory (first release)

Svelte 5 components in `packages/core/src/lib/`. Props sketch:

- **Button** — `variant: 'primary' | 'ghost' | 'danger'`, `rarity?: number`,
  `size: 'sm' | 'md' | 'lg'`
- **Panel** — `variant: 'stone' | 'void' | 'parchment'`, `rarity?: number`,
  optional `header` slot (`stone` = textured canvas panel, `void` = flat
  near-black inset for pop-overs/listing bodies, `parchment` = warm light-sand
  inset reserved for lore/quest flavor text)
- **GameCard** — `icon`, `name`, `rarity`, `grimm?: boolean`, `iv?: number`,
  `level?: number`, `holo?: boolean`, `size`; rarity frame + holo hover
- **RarityBadge** — `rarity`, `grimm?: boolean`; char and Grimm tier names/colors
- **StatBlock** — `label`, `value`, `icon?`
- **ProgressBar** — `value`, `max`, `variant: 'health' | 'lien' | 'xp'`
- **LienAmount** — `amount`, `size`; renders `Ⱡ` with mono font
- **Toast** — store-based API (`toasts.add({ title, body, flavor? })`), bot-flavored
- **Modal** — `open`, `title`, `rarity?`
- **Tabs** — `items`, `bind:value`
- **Input** — `label`, `error`
- **Skeleton** — `variant: 'card' | 'text' | 'block'`
- **TileGrid** — `cols`, `rows`, `tiles`; dungeon tile motif

Helpers:

- `rarity.ts` — `tierToken(rarity, grimm?)`, `tierName(rarity, grimm?)`;
  ports of the Go/TS rarity maps already in the codebase
- `lien.ts` — `formatLien(n)` with locale-aware grouping
- `motion.ts` — GSAP easing exports (7. Motion)

## 9. Docs site (apps/docs)

SvelteKit, dark-first, no workbench dependency — examples ARE the real
components:

- `/` — landing: the kit's identity in one screen
- `/foundations/color` — live token swatches for every family, incl. rarity
  treatments and holo demo
- `/foundations/type` — type scale with real faces
- `/foundations/motion` — motion tokens + keyframe demos
- `/components` — every component with live playground (props controls)
- `/patterns` — composed examples: market listing card, dungeon HUD,
  profile panel
- `/kitchen-sink` — everything on one page for eyeball regression

## 10. Handoff contract (for the rwbyadv3 implementing agent)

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

## 11. Testing & verification

- `npm run check` (svelte-check) clean in both packages
- `npm run build` succeeds for `packages/core` (svelte-package + vite lib) and
  `apps/docs` (SvelteKit static build)
- Tailwind smoke: a test stylesheet importing `tokens.css` compiles via the
  Tailwind CLI and contains a generated `bg-rarity-legendary` utility
- Visual verification: docs site pages render all components; holo/glow
  treatments checked in a real browser

## 12. Milestones

1. **M1 — Scaffold + tokens:** workspaces, tokens.css (all families from §5),
   fonts vendored
2. **M2 — Primitives:** primitives.css, stone texture, focus states, keyframes
3. **M3 — Components:** full §8 inventory + helpers
4. **M4 — Docs site:** all §9 pages live
5. **M5 — Polish + handoff:** smoke tests green, §10 verified against a scratch
   consumer

## 13. Decisions locked

- Approach A (npm-workspace monorepo) — approved
- Full kit: tokens + primitives + Svelte components + docs site — approved
- All four aesthetic anchors carried: collector, dungeon, bot familiarity,
  RWBY four-color — approved
- Standalone first delivery; www migration is a later, separate task — approved
- Core values of rarity scales stay the game's canonical embed colors — locked
  (player recognition over palette smoothing)

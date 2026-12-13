# Improvement Brief — read this before changing anything

You are taking over the RWBY Design System after a full design → spec → plan → implement → review cycle. This file orients you; the authoritative documents are:

- `design/spec/superpowers/specs/2026-12-12-rwby-design-system-design.md` — the design spec (color tables §5, type §6, shape/motion §7, components §8, docs §9, handoff contract §10). **Binding authority.**
- `design/spec/superpowers/plans/2026-12-12-rwby-design-system.md` — the implementation plan (task structure, interfaces, exact test values).
- `README.md` — the consumer-facing handoff contract for integrating into `rwbyadv3`.

## Why this exists (project context)

RWBY Adventures is a Discord card game set in the RWBY fandom, built across three codebase iterations:

1. **v1** (`~/workspace/RWBY-Adventures`) — the original Go Discord bot. The game's entire visual identity was born here and still lives here: rarity embed colors (characters Common→Collector, Grimm Normal→Bloody), generated card icons/win-gifs, the tile-based dungeon mini-game on its deep purple canvas (`#392258`), the Lien currency `Ⱡ`, gods/Ambrosius flavor art. Web "pages" were Go-generated files — no real web surface, no stylesheet.
2. **v2** (`~/workspace/RWBY-Adventuresv2`) — a microservices attempt. Front-ends (Vue + Vuetify, e.g. the dungeon game) each hardcoded their styling ad hoc — the identity fragmented across per-app choices and nothing was reusable.
3. **v3** (`~/workspace/rwbyadv3`) — the current consolidated Go monolith (Echo) with a real `www/` front: SvelteKit 5 + Tailwind 4 (market, trades, dungeons, landing). Functional, but styled with generic Tailwind slate/indigo/red — zero game identity, and every new page would drift further from the game.

**The problem this repo solves:** the game's look is scattered across Discord embeds, generated images, and per-page hardcoding. There is no single source of truth, so the web can't feel like the game — it feels like a generic admin panel wearing the game's name. The owner wants the web to be the **continuation of playing**: a collector should recognize their card's tier at a glance, a dungeon runner should feel the purple canvas, the Lien glyph should be theirs.

**What this repo is for:** (a) extract that scattered visual DNA into one authoritative token file — the exact embed colors, the canvas ramp, treatments, type, motion; (b) make it consumable from anywhere (framework-agnostic CSS vars + Tailwind 4 utilities from the same file); (c) provide game-native components so web pages *compose* game UI instead of reinventing it. The owner's explicit constraints for the feel: **unique, not pompous, not minimalist** — collector warmth and dungeon atmosphere over corporate polish. Scope of the first delivery was deliberately the standalone kit + docs site; integrating it into `www/` is a separate follow-up done by another agent via README's §10 contract.

Provenance note: the aesthetic direction wasn't invented — the owner selected it during a brainstorming round: all four identity anchors (collector, dungeon, bot familiarity, RWBY four-color), full-kit scope, dark-first. The spec's §5 rarity tables are transcribed from v1's `ConfigRarities.go`/embed logic, not chosen by taste.

## State of the world

- Branch `feat/design-system` (main holds only docs). 31 commits, all reviewed: per-task gates, a whole-branch review, one 6-fix wave, and a scoped re-review — all clean.
- Verified green on HEAD: `npm run build`, `npm run check` (0 errors, both workspaces), `npm run test` (151 tests).
- Visual pass done in the second session (see below). Playwright's Chromium is available on the host for screenshots.

## Visual pass and redesign (2026-12-12, second session)

The browser pass was done (Playwright Chromium, headless). Findings and changes:

- **Root bug: components rendered unstyled.** Their Tailwind classes were never generated because Tailwind's auto-detection skips `node_modules` and gitignored folders. `tokens.css` now carries `@source "../src/lib";` so importing it is enough. `tests/tailwind.test.ts` proves it by compiling from a temp folder outside the package (fails without the line).
- **Portrait-first GameCard.** The card *is* the character art (square window, `object-cover`), as in the bot. Tier gradient frame is 2px. IV is tinted with the tier's bright color (the near-black Bloody ramp falls back to high ink). Emoji fallback sits on the tier's dim color. Holo lives in `.ra-holo` in `primitives.css`: an iridescent foil built from the rarity palette, driven by the pointer — the sheen tracks the cursor and the card tilts in 3D toward it, no idle loop; at rest it keeps a quiet static foil, and under `prefers-reduced-motion` the tilt is disabled while the sheen still follows the pointer.
- **Panel rarity = Discord embed bar.** A 4px tier-colored left edge, other edges tinted toward the tier, glow kept. The header is no longer uppercase.
- **All-caps only for micro-labels** (StatBlock, Input label, RarityBadge, Button). Headings, tabs and toast titles are title case.
- **TileGrid follows v1's board.** Parchment tiles (art multiplied in, so v1's white-backed icons sit flush) on the canvas-4 dungeon purple, fog cells dark. New `current` prop marks the player's cell (torch ring, `aria-current="location"`).
- **New `CardReveal`.** A face-down card that flips on `--ra-ease-spring` and flares in its tier color. Docs pattern: "Pack opening".
- **`.ra-backdrop` primitive.** A torch-lit canvas page background.
- **Docs.** Real v1 art in `design/docs/static/art/` (portraits, Grimm, dungeon tiles), demo data in `design/docs/src/lib/demo.ts` (relative imports; SvelteKit 3 has no `$lib`), a rebuilt home page, and title-case headings.
- **Smaller fixes.** The Color page "core" swatch referenced a non-existent `-core` var. Button disabled now has a visual state, and `onclick` receives the `MouseEvent`. The patterns purchase can no longer go negative.

**Resolved (2026-12-13):** the kit moved into the rwbyadv3 monorepo under `design/` (history kept), as npm workspaces next to `www/`. `www/` links it, and core exports its sources directly (no `dist` needed).

## What this is (design intent — do not drift from it)

A standalone design system so any RWBY Adventures web surface feels like a **continuation of the game**: collector card warmth, dungeon-canvas atmosphere, Discord-bot familiarity, RWBY four-color identity. Dark-first. Explicitly **not pompous, not minimalist**. Concretely:

- **Rarity is the loudest voice.** Game-canonical embed colors are kept byte-exact as `core` values (`common #808080 … collector #FF0000`; Grimm `normal #808080 … bloody #121212`) — players recognize them; never "improve" them. Each tier has `dim`/`bright` ramps plus `-glow`/`-frame` treatment tokens. Collector = red→gold sweep, legendary = gold, bloody = crimson rim on near-black (bloody's identity lives in its treatment, not its fill).
- **The canvas is the game's dungeon purple** (`#392258` family, 7-step ramp down to `#120A1C`). Torchlight amber (`--ra-torch`) is the interactive accent.
- **RWBY four-color** (red/white/black/yellow) is a working section/accent system, always subordinate to rarity.
- **Type:** Chakra Petch (display/HUD) over Sora (body) over JetBrains Mono (stats). All OFL, vendored woff2, incl. latin-ext for the Lien glyph `Ⱡ` (U+2C60).
- **Motion:** snappy 150–350 ms ease-out for interactions; springy overshoot (`back.out(1.4)` / `--ra-ease-spring`) reserved for legendary/pack moments. Keyframes: `holo-shimmer`, `glow-pulse`, `tile-step`.

## Architecture (decisions + why)

1. **npm workspaces in rwbyadv3**: `design/core` (`@rwby/design-core`) + `design/docs` (`@rwby/docs`) + `www`, one root lockfile. Core has **zero runtime dependencies** (svelte is a peer) and is consumed from source.
2. **Dual token consumption from one file**: `css/tokens.css` is plain `:root { --ra-* }` vars + a `@theme { --color-*: var(--ra-*); --font-*: var(--ra-font-*) }` alias block. Tailwind 4 consumers get utilities (`bg-rarity-legendary`); everyone else gets `var(--ra-*)`. Proven by a compile test (`tests/tailwind.test.ts`). Browsers ignore the unknown `@theme` at-rule. Known residual: Tailwind's documented pattern for var-referencing aliases is `@theme inline` — current form works (compile-proven); switch only if you hit opacity-modifier/shadow quirks, and note `color-mix()` browser baseline.
3. **Build**: `@sveltejs/package` (svelte-package, input `src` → `dist`). Exports: `.`, `./tokens.css`, `./primitives.css`, `./fonts/*`. `primitives.css` line 1 imports `./fonts.css`, so consumers import exactly two stylesheets.
4. **Helpers are the single rarity authority**: `tierToken(rarity, grimm=false)` returns `--ra-`-prefixed names, clamps out-of-range/negative/undefined/NaN to index 0 at runtime. Components consume treatments via `var(${tierToken(rarity)}-glow)` etc. Never duplicate the tier maps.
5. **SvelteKit 3 quirk**: it rejects `svelte.config.js` (`config_file_unsupported`) — kit options live in `vite.config.ts`'s `sveltekit({...})`. Don't "fix" this back.
6. **Docs are prerendered** (`prerender = true`, adapter-static), read live tokens (no hex in page styling; spec hex only as caption text). The docs are the regression surface: `/components` playground, `/kitchen-sink`, `/patterns`.

## Improvement surface (triaged, in rough priority order)

**1. Judge and tune the feel (highest value, needs eyes).** The palette/type/treatments are faithful to the game's *data*, but nobody has seen the shimmer breathe. Candidates to evaluate: holo sweep speed/opacity, legendary glow intensity, stone texture strength, spacing rhythm. The token system makes this cheap — it's all in `tokens.css`/`primitives.css`.

**2. Motion depth.** The spec reserves springy overshoot for pack/legendary moments; it's barely used. The obvious evolution: a pack-opening/loot-reveal pattern (GameCard flip + shimmer + scale spring) as a composed docs pattern + component. GSAP easings already exist in `src/lib/motion.ts` for www parity.

**3. A11y — done (2026-12-13):** Modal now traps Tab/Shift+Tab inside the dialog (wraps at the first/last focusable element; focus-in on open, focus-restore on close and Escape-close kept). Tabs wire each tab's `id`, `aria-controls` and `aria-selected` to a `role="tabpanel"` panel carrying `id` and `aria-labelledby`, prefixed with a per-instance `$props.id()`; an optional `children` snippet renders the selected panel's content (the docs' external content-swap usage is unaffected). Every component accepts `...rest` and spreads it on its root (`class` — and the computed `style` where one exists — is merged, never replaced), so consumers can pass `id`/`data-*`/`aria-*`; ProgressBar is labelable through rest `aria-label`/`aria-labelledby` (its `ariaLabel` prop still wins). Covered by `tests/focus-trap.test.ts`, the Tabs ARIA tests in `tests/forms.test.ts` and `tests/rest-props.test.ts`.

**4. API ergonomics — done (2026-12-13):** `Button.onclick` is `(event: MouseEvent) => void`; disabled buttons have a visual treatment (`opacity-45`, `saturate-50`, `cursor-not-allowed`) with hover brightness scoped to `enabled:hover:` and the rarity glow to `:not(:disabled):hover` (verified, was already fixed in the visual pass). The "only Button forwards events" gap is closed by the rest-props pass in item 3: every component's root now carries handler props through to the consumer.

**5. Token hygiene:** type scale (§6 rem values) is data in the docs page, not tokens; motion-page long-sweep duration (1.5 s) is untokenized; consider `@theme inline`.

**6. Font economics:** `sora-400` and `sora-600` woff2 are byte-identical (Google serves Sora as a variable font) — one file could serve both faces; `fetch-fonts.mjs` emits `fonts.css` in response order (not byte-stable across upstream reordering).

**7. Test strictness nits** (all small): `tokens.test.ts` `themeBlock!` null guards + brace-flat `@theme` extraction assumption; `glow-pulse`/`tile-step` stop-ordering unasserted; primitives first-line test tolerates BOM; tailwind test `stdio: 'pipe'` would silence CLI noise, its `--ra-canvas-0` assertion checks name not value, 120 s timeout is generous; fractional-rarity clamp (`2.5` → index 0) implemented but untested.

**8. Docs polish:** duplicated `head`/section-header snippets across pages (file-scoped by design — a shared snippet needs a docs-components decision); Toaster demo shows only triggers (fixed-position target at page bottom); patterns `buyListing()` can go negative (copy-safety for exemplars); docs nav/motion use raw `--ra-canvas-*` where semantic names exist (§5.8 says page code should use the semantic layer; `/foundations/color` is exempt by design).

**9. Spec non-goals you may want to revisit:** light mode (dark-first was v1 scope), npm publishing (git dep was the contract).

## Gotchas

- Node `>=22` engines; host runs v24.14.1 which trips jsdom's `^24.15.0` floor — EBADENGINE warnings on install are harmless noise.
- Run workspace commands with `-w @rwby/design-core` / `-w @rwby/docs` from the repo root.
- `scripts/fetch-fonts.mjs` needs network (Google Fonts css2 with a woff2 UA); vendored artifacts are canonical, the script is the regenerator, idempotent, fails loudly on shape change.
- `Ⱡ` is U+2C60 (LATIN CAPITAL LETTER L WITH DOUBLE BAR) — covered only by the JetBrains Mono latin-ext subset.
- Consumer import order is load-bearing: `@import 'tailwindcss';` → `@import '@rwby/design-core/tokens.css';` → `@import '@rwby/design-core/primitives.css';`.

## Integration into rwbyadv3 (someone else's job — fully specified)

`README.md` carries the §10 handoff contract: git-dep install, import order, `www/src/lib/card.ts` `rarityToColor()` → `tierToken(rarity)` (behavior-compatible, tier order 0–5), migration order (landing → market → trade → dungeons shell), www keeps GSAP with `motion.ts` easings.

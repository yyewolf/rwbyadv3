# RWBY Design System Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `@rwby/design-core` (tokens + primitives + Svelte 5 components) and its SvelteKit docs site, making any RWBY Adventures web surface feel like the game.

**Architecture:** npm-workspace monorepo per spec §4. `packages/core` builds with `@sveltejs/package` (svelte-package — the Svelte-idiomatic compiler for component libs; this refines the spec's "Vite lib build", which stays true in spirit: Vite toolchain, compiled output). Tokens are plain `:root` CSS vars with a Tailwind 4 `@theme` alias block in the same file, giving dual consumption from one file. `apps/docs` is a static SvelteKit app consuming core as a workspace dep.

**Tech Stack:** Svelte 5 (runes), TypeScript, Tailwind 4 (`@theme`), `@sveltejs/package`, SvelteKit 3 + adapter-static, Vitest + @testing-library/svelte.

**Spec:** `docs/superpowers/specs/2026-12-12-rwby-design-system-design.md`

## Global Constraints

- npm workspaces (`packages/*`, `apps/*`), root `"private": true`, `"engines": { "node": ">=22" }`
- Dependency majors match www: `svelte ^5`, `tailwindcss ^4`, `vite ^8`, `@sveltejs/kit ^3`, `typescript ^6`; vitest/@testing-library at current latest
- `packages/core` has **zero runtime dependencies** (`svelte` is a peerDependency); everything else is devDependencies
- All custom CSS variables use the `--ra-` prefix; Tailwind utilities come only from `@theme` aliases (`--color-*`, `--font-*`)
- Every color value is copied **verbatim** from spec §5 tables; rarity `core` values are the game's exact embed colors — never "improve" them
- Fonts: woff2 only, SIL OFL, self-hosted in `packages/core/fonts/`
- Svelte components use runes syntax only (`$props()`, `$bindable()`), no legacy `export let`
- Conventional commits (`feat:`, `test:`, `docs:`, `chore:`); every task ends with its verification command green before the commit step
- Docs site is dark-first; every docs page imports tokens + primitives before any styling

## Review Focus

Five failure modes the spec implies that a person will hit; each is pinned by a test in the owning task:

1. **Out-of-range rarity** (`rarity: 9`, `-1`, `undefined`) must fall back to Common (characters) / Normal (Grimm), never throw or emit a broken CSS var — pinned in Task 5 unit tests.
2. **tokens.css consumed without Tailwind** must still resolve all `--ra-*` vars (browsers ignore the unknown `@theme` at-rule) — pinned in Task 2 (`:root` block completeness) and Task 6 (Tailwind compile does not alter them).
3. **Bloody Grimm tier** (near-black core on a purple canvas) must remain legible through its glow/frame treatment tokens existing and being non-black — pinned in Task 2 test.
4. **Missing font files** must fail the build loudly, not silently render fallbacks — pinned in Task 3 file-existence test.
5. **formatLien with edge numbers** (negative, zero, fractional) must render a sane string with the `Ⱡ` glyph — pinned in Task 5 unit tests.

---

### Task 1: Workspace + core skeleton

**Files:**
- Create: `package.json`, `.gitignore`
- Create: `packages/core/package.json`, `packages/core/svelte.config.js`, `packages/core/vitest.config.ts`, `packages/core/src/lib/index.ts`

**Interfaces:**
- Produces: workspace scripts `npm run build|check|test` routing to `packages/core` (and later `apps/docs`); package name `@rwby/design-core` with exports map `.` → `./dist/index.js`, `./tokens.css` → `./css/tokens.css`, `./primitives.css` → `./css/primitives.css`, `./fonts/*` → `./fonts/*`

- [ ] **Step 1: Write root `package.json`**

```json
{
  "private": true,
  "workspaces": ["packages/*", "apps/*"],
  "engines": { "node": ">=22" },
  "scripts": {
    "build": "npm run build -w packages/core",
    "check": "npm run check -w packages/core",
    "test": "npm run test -w packages/core"
  }
}
```

- [ ] **Step 2: Write `packages/core/package.json`** — name `@rwby/design-core`, version `0.1.0`, `"type": "module"`, `"svelte": "./dist/index.js"`, exports map from Interfaces, `"peerDependencies": { "svelte": "^5.0.0" }`, devDependencies: `@sveltejs/package`, `@sveltejs/vite-plugin-svelte`, `svelte`, `svelte-check`, `typescript`, `vite`, `vitest`, `@testing-library/svelte`, `jsdom` (majors per Global Constraints)

- [ ] **Step 3: Write `packages/core/svelte.config.js`** — `export default { preprocess: vitePreprocess() }` importing from `@sveltejs/vite-plugin-svelte`

- [ ] **Step 4: Write `packages/core/vitest.config.ts`** — svelte plugin, `environment: 'jsdom'`

- [ ] **Step 5: Write `.gitignore`** — `node_modules/`, `packages/core/dist/`, `apps/docs/.svelte-kit/`, `apps/docs/build/`

- [ ] **Step 6: Write empty `packages/core/src/lib/index.ts`** — `export {};`

- [ ] **Step 7: Install and verify build**

Run: `npm install && npm run build`
Expected: `svelte-package` emits `dist/`, exit 0

- [ ] **Step 8: Commit** — `chore: scaffold npm workspace with @rwby/design-core skeleton`

---

### Task 2: tokens.css

**Files:**
- Create: `packages/core/css/tokens.css`
- Test: `packages/core/tests/tokens.test.ts`

**Interfaces:**
- Produces: every `--ra-*` var named in spec §5 (canvas ramp, ink, torch, `--ra-rarity-<tier>-{dim,core→bare,bright}` for 6 char tiers, `--ra-grimm-<tier>-{...}` for 6 grimm tiers, teams, semantics `--ra-surface`, `--ra-surface-raised`, `--ra-ink`, `--ra-line`, `--ra-link`, `--ra-danger`, `--ra-success`), plus `--ra-font-display|body|mono`, `--ra-radius-sm|md|lg`, and `@theme` aliases `--color-*: var(--ra-*)` and `--font-*: var(--ra-font-*)`

- [ ] **Step 1: Write the failing test** — read `css/tokens.css`, assert with regex: `--ra-canvas-4: #392258`, `--ra-rarity-legendary: #FFD700`, `--ra-grimm-bloody: #121212`, all 6 char + 6 grimm `dim/core/bright` triplets present, `--ra-grimm-bloody-glow` exists and is NOT `#121212` (Review Focus 3), file contains a `:root` block with vars outside any `@theme` (Review Focus 2), `@theme` block aliases `--color-rarity-legendary: var(--ra-rarity-legendary)`

- [ ] **Step 2: Run test, expect FAIL** — `npm run test -- tokens` (file not found / assertions fail)

- [ ] **Step 3: Write `css/tokens.css`** — structure: `:root { ...all --ra-* vars with spec §5 values... }` then `@theme { --color-canvas-0: var(--ra-canvas-0); ... --color-rarity-<tier>: var(--ra-rarity-<tier>); ... --font-display: var(--ra-font-display); }`. Semantic layer aliases ramps (`--ra-surface: var(--ra-canvas-1)`, `--ra-link: var(--ra-torch)`, etc.). Include one treatment var per rarity tier: `--ra-rarity-<tier>-glow` (box-shadow recipe string, e.g. `0 0 18px 2px`) and `--ra-rarity-<tier>-frame` (border gradient colors); collector = red→gold sweep, legendary = gold, bloody = crimson rim on near-black

- [ ] **Step 4: Run test, expect PASS** — `npm run test`

- [ ] **Step 5: Commit** — `feat: add token foundation (canvas, rarity, grimm, teams, semantics)`

---

### Task 3: Fonts

**Files:**
- Create: `packages/core/scripts/fetch-fonts.mjs`
- Create (generated): `packages/core/fonts/*.woff2`, `packages/core/css/fonts.css`
- Test: `packages/core/tests/fonts.test.ts`

**Interfaces:**
- Produces: `css/fonts.css` with 5 `@font-face` rules (Chakra Petch 600/700, Sora 400/600, JetBrains Mono 500), all `src` pointing at `../fonts/*.woff2` (Review Focus 4)

- [ ] **Step 1: Write the failing test** — assert `fonts/` contains exactly 5 woff2 files matching `chakra-petch-(600|700)-latin.woff2`, `sora-(400|600)-latin.woff2`, `jetbrains-mono-500-latin.woff2`, and `css/fonts.css` contains 5 `@font-face` blocks whose `src` paths resolve to existing files

- [ ] **Step 2: Run test, expect FAIL**

- [ ] **Step 3: Write `scripts/fetch-fonts.mjs`** — fetch `https://fonts.googleapis.com/css2?family=Chakra+Petch:wght@600;700&family=Sora:wght@400;600&family=JetBrains+Mono:wght@500&display=swap` with a woff2-capable User-Agent header, keep only `/* latin */` blocks, download each URL into `fonts/` with the canonical names from Step 1, emit `css/fonts.css` with `font-display: swap` and `unicode-range` preserved from the Google CSS. Script is idempotent and exits non-zero if any download fails

- [ ] **Step 4: Run the script, then run test, expect PASS** — `node scripts/fetch-fonts.mjs && npm run test`

- [ ] **Step 5: Commit** — `feat: vendor OFL fonts (Chakra Petch, Sora, JetBrains Mono)`

---

### Task 4: primitives.css

**Files:**
- Create: `packages/core/css/primitives.css`
- Test: `packages/core/tests/primitives.test.ts`

**Interfaces:**
- Consumes: `--ra-*` vars from Task 2, font files from Task 3
- Produces: `.ra-panel-stone` (spec §7 texture recipe: radial highlight over `linear-gradient(180deg, var(--ra-canvas-2), var(--ra-canvas-1))`, 1px `var(--ra-line)` border), global `:focus-visible` ring (2px `var(--ra-torch)`, 2px offset), thin purple scrollbars, `@keyframes holo-shimmer` (background-position sweep), `glow-pulse` (box-shadow breathing), `tile-step` (translateY hop); first line `@import './fonts.css';`

- [ ] **Step 1: Write the failing test** — assert file starts with the fonts import, contains `.ra-panel-stone`, `:focus-visible`, `@keyframes holo-shimmer`, `@keyframes glow-pulse`, `@keyframes tile-step`

- [ ] **Step 2: Run test, expect FAIL**

- [ ] **Step 3: Write `css/primitives.css`** per Interfaces

- [ ] **Step 4: Run test, expect PASS**

- [ ] **Step 5: Commit** — `feat: add primitives (stone texture, focus rings, scrollbars, keyframes)`

---

### Task 5: Helpers (rarity, lien, motion)

**Files:**
- Create: `packages/core/src/lib/rarity.ts`, `packages/core/src/lib/lien.ts`, `packages/core/src/lib/motion.ts`
- Modify: `packages/core/src/lib/index.ts` (re-export all three)
- Test: `packages/core/tests/helpers.test.ts`

**Interfaces:**
- Produces (used by all component tasks):
  - `CHAR_TIERS` / `GRIMM_TIERS` readonly tuples: `['common','uncommon','rare','very-rare','legendary','collector']`, `['normal','abnormal','sparse','freaky','mysterious','bloody']`
  - `tierName(rarity: number, grimm = false): string` → `'Very Rare'`, `'Freaky'` etc. (human game names)
  - `tierToken(rarity: number, grimm = false): string` → `'--ra-rarity-legendary'`, `'--ra-grimm-bloody'`; out-of-range/negative/undefined clamps to index 0 (Review Focus 1)
  - `formatLien(n: number): string` → `'1,234 Ⱡ'` via `Intl.NumberFormat('en-US')`, zero decimals; negatives keep the minus sign (Review Focus 5)
  - `EASE_OUT = 'power2.out'`, `EASE_SPRING = 'back.out(1.4)'`

- [ ] **Step 1: Write the failing tests** — table-driven: `tierToken(4) === '--ra-rarity-legendary'`; `tierToken(3, true) === '--ra-grimm-freaky'`; `tierToken(9)`, `tierToken(-1)`, `tierToken(undefined as unknown as number)` all `'--ra-rarity-common'`; `tierName(5) === 'Collector'`; `tierName(3, true) === 'Freaky'`; `formatLien(1234) === '1,234 Ⱡ'`; `formatLien(0) === '0 Ⱡ'`; `formatLien(-50) === '-50 Ⱡ'`; `formatLien(1234.9) === '1,235 Ⱡ'`

- [ ] **Step 2: Run tests, expect FAIL**

- [ ] **Step 3: Implement the three modules** per Interfaces (pure functions, no DOM)

- [ ] **Step 4: Run tests, expect PASS** — `npm run test`

- [ ] **Step 5: Commit** — `feat: add rarity, lien and motion helpers with fallback clamping`

---

### Task 6: Tailwind dual-consumption smoke test

**Files:**
- Create: `packages/core/tests/fixtures/tw.css`, `packages/core/tests/fixtures/probe.html`
- Create: `packages/core/tests/tailwind.test.ts`
- Modify: `packages/core/package.json` (add devDep `@tailwindcss/cli`)

**Interfaces:**
- Consumes: `css/tokens.css` from Task 2
- Produces: proof that `@import 'tailwindcss'; @import '../../css/tokens.css';` compiles and generates utilities `bg-rarity-legendary`, `text-ink`, `font-display`

- [ ] **Step 1: Write fixtures** — `tw.css` as in Interfaces; `probe.html` with `<div class="bg-rarity-legendary text-ink font-display">`

- [ ] **Step 2: Write the failing test** — `execSync('npx @tailwindcss/cli -i tests/fixtures/tw.css -o tests/fixtures/tw.out.css --content tests/fixtures/probe.html')`, then assert output contains `.bg-rarity-legendary` and `--color-rarity-legendary`. Clean up the output file in `afterAll`

- [ ] **Step 3: Run test, expect FAIL** (cli not installed)

- [ ] **Step 4: `npm install`, run test, expect PASS**

- [ ] **Step 5: Commit** — `test: prove tailwind 4 dual consumption of tokens`

---

### Task 7: Button + RarityBadge

**Files:**
- Create: `packages/core/src/lib/components/Button.svelte`, `packages/core/src/lib/components/RarityBadge.svelte`
- Modify: `packages/core/src/lib/index.ts`
- Test: `packages/core/tests/button.test.ts`

**Interfaces:**
- Consumes: `tierToken`, `tierName` (Task 5), keyframes/vars (Tasks 2/4)
- Produces:
  - `Button` props: `{ variant?: 'primary' | 'ghost' | 'danger'; rarity?: number; size?: 'sm' | 'md' | 'lg'; type?: 'button' | 'submit'; children: Snippet }` — `primary` = torch gradient, `ghost` = canvas surface, `danger` = `--ra-danger`; when `rarity` is set, border/glow use `var(${tierToken(rarity)})`; sizes map to `text-xs/py-1.5`, `text-sm/py-2`, `text-base/py-2.5`; display font, `ra-focus` behavior via global focus rule
  - `RarityBadge` props: `{ rarity: number; grimm?: boolean }` — pill with `color: var(--ra-...-bright)`, `background: color-mix(in oklab, var(--ra-...-dim) 60%, transparent)`, label from `tierName`

- [ ] **Step 1: Write the failing render test** — mount `Button` with `variant="danger"`, `rarity={4}`; assert rendered element has the danger class and inline style containing `--ra-rarity-legendary`; mount `RarityBadge rarity={3}` and assert text `Very Rare`

- [ ] **Step 2: Run test, expect FAIL**

- [ ] **Step 3: Implement both components** (runes, per Interfaces)

- [ ] **Step 4: Run test + `npm run check`, expect PASS** (svelte-check clean)

- [ ] **Step 5: Commit** — `feat: add Button and RarityBadge components`

---

### Task 8: Panel + GameCard

**Files:**
- Create: `packages/core/src/lib/components/Panel.svelte`, `packages/core/src/lib/components/GameCard.svelte`
- Modify: `packages/core/src/lib/index.ts`
- Test: `packages/core/tests/gamecard.test.ts`

**Interfaces:**
- Consumes: `tierToken` (Task 5), `.ra-panel-stone`, `holo-shimmer` keyframe (Task 4), treatment vars (Task 2)
- Produces:
  - `Panel` props: `{ variant?: 'stone' | 'void' | 'parchment'; rarity?: number; header?: Snippet; children: Snippet }` — `stone` uses `.ra-panel-stone`, `void` = `--ra-canvas-0` inset, `parchment` = warm light-sand (`#EDE3CE` base, `--ra-ink`-on-light text tokens `--ra-parchment-ink` added to tokens.css); when `rarity` set, 1px lit border via treatment var
  - `GameCard` props: `{ icon: string; name: string; rarity: number; grimm?: boolean; iv?: number; level?: number; holo?: boolean; size?: 'sm' | 'md' | 'lg' }` — frame border + glow from tier treatment vars, holo shimmer overlay rendered only when `holo === true || rarity >= 4`, name in display font, iv/level in mono with `formatLien`-style alignment

- [ ] **Step 1: Write the failing render test** — mount `GameCard` with `rarity={4}`, `iv={98.5}`; assert frame style contains `--ra-rarity-legendary` and a `.ra-holo` element exists; mount with `rarity={0}`, `holo={false}` and assert no `.ra-holo`; mount `Panel variant="parchment"` and assert parchment class

- [ ] **Step 2: Run test, expect FAIL**

- [ ] **Step 3: Implement both components**; add `--ra-parchment`, `--ra-parchment-ink` vars to `css/tokens.css` (test from Task 2 still passes)

- [ ] **Step 4: Run tests + `npm run check`, expect PASS**

- [ ] **Step 5: Commit** — `feat: add Panel and GameCard with rarity frames and holo`

---

### Task 9: StatBlock + ProgressBar + LienAmount

**Files:**
- Create: `packages/core/src/lib/components/StatBlock.svelte`, `packages/core/src/lib/components/ProgressBar.svelte`, `packages/core/src/lib/components/LienAmount.svelte`
- Modify: `packages/core/src/lib/index.ts`
- Test: `packages/core/tests/hud.test.ts`

**Interfaces:**
- Consumes: `formatLien` (Task 5)
- Produces:
  - `StatBlock` props: `{ label: string; value: string | number; icon?: string }` — label in `--ra-ink-lo` uppercase display font, value in mono
  - `ProgressBar` props: `{ value: number; max: number; variant?: 'health' | 'lien' | 'xp' }` — track `--ra-canvas-0`, fills: health = `#E3374A` (`--ra-team-red`), lien = `--ra-torch`, xp = `--ra-grimm-sparse-bright`; width `min(100, value/max*100)%`, no negative widths
  - `LienAmount` props: `{ amount: number; size?: 'sm' | 'md' | 'lg' }` — renders `formatLien(amount)` in mono

- [ ] **Step 1: Write the failing render test** — `ProgressBar` with `value={120} max={100}` clamps to 100%; `LienAmount amount={1250}` renders `1,250 Ⱡ`; `StatBlock` renders label and value nodes

- [ ] **Step 2: Run test, expect FAIL**

- [ ] **Step 3: Implement the three components**

- [ ] **Step 4: Run tests + `npm run check`, expect PASS**

- [ ] **Step 5: Commit** — `feat: add StatBlock, ProgressBar, LienAmount HUD components`

---

### Task 10: Toast + Modal

**Files:**
- Create: `packages/core/src/lib/stores/toasts.ts`, `packages/core/src/lib/components/Toaster.svelte`, `packages/core/src/lib/components/Modal.svelte`
- Modify: `packages/core/src/lib/index.ts`
- Test: `packages/core/tests/feedback.test.ts`

**Interfaces:**
- Consumes: Panel (Task 8), Button (Task 7), tokens
- Produces:
  - `toasts` store: `{ subscribe; add(t: { title: string; body?: string; flavor?: 'info' | 'success' | 'danger' }): void; dismiss(id: number): void }` — ids increment from 1; `add` auto-dismisses after 5 s
  - `Toaster` props: none — renders the store's stack bottom-right, bot-flavored styling (`info` = rare-blue edge, `success` = uncommon-green, `danger` = collector-red)
  - `Modal` props: `{ open: boolean; title: string; rarity?: number; onclose?: () => void; children: Snippet }` — backdrop `rgb(18 10 28 / 0.7)`, Panel-based body, Escape and backdrop-click call `onclose`

- [ ] **Step 1: Write the failing tests** — store: `add` twice → two entries, ids 1 and 2; `dismiss(1)` leaves one; Modal: set `open`, dispatch Escape, assert `onclose` called

- [ ] **Step 2: Run tests, expect FAIL**

- [ ] **Step 3: Implement store + components**

- [ ] **Step 4: Run tests + `npm run check`, expect PASS**

- [ ] **Step 5: Commit** — `feat: add toast store, Toaster and Modal`

---

### Task 11: Tabs + Input + Skeleton + TileGrid

**Files:**
- Create: `packages/core/src/lib/components/Tabs.svelte`, `packages/core/src/lib/components/Input.svelte`, `packages/core/src/lib/components/Skeleton.svelte`, `packages/core/src/lib/components/TileGrid.svelte`
- Modify: `packages/core/src/lib/index.ts`
- Test: `packages/core/tests/forms.test.ts`

**Interfaces:**
- Consumes: tokens/primitives
- Produces:
  - `Tabs` props: `{ items: { id: string; label: string }[]; value: string }` with `value = $bindable()` — active tab uses torch underline
  - `Input` props: `{ label?: string; error?: string; type?: string; value: string }` with `value = $bindable()` — label in display font, error in `--ra-danger` with red border
  - `Skeleton` props: `{ variant?: 'card' | 'text' | 'block' }` — canvas-tinted pulse blocks
  - `TileGrid` props: `{ cols: number; rows: number; tiles?: (string | null)[] }` — CSS grid of square cells (`grid-template-columns: repeat(cols, 1fr)`, aspect-square), tile icons or void fill

- [ ] **Step 1: Write the failing render test** — Tabs `bind:value` updates on click; Input reflects typed value; TileGrid `cols={3} rows={2}` renders 6 cells

- [ ] **Step 2: Run test, expect FAIL**

- [ ] **Step 3: Implement the four components**

- [ ] **Step 4: Run tests + `npm run check`, expect PASS**

- [ ] **Step 5: Commit** — `feat: add Tabs, Input, Skeleton, TileGrid`

---

### Task 12: Docs app scaffold

**Files:**
- Create: `apps/docs/package.json`, `apps/docs/svelte.config.js`, `apps/docs/vite.config.ts`, `apps/docs/tsconfig.json`, `apps/docs/src/app.css`, `apps/docs/src/app.html`, `apps/docs/src/routes/+layout.svelte`, `apps/docs/src/routes/+layout.ts`, `apps/docs/src/routes/+page.svelte`, `apps/docs/static/robots.txt`
- Modify: root `package.json` scripts (`build`/`check`/`test` to also cover `apps/docs`)

**Interfaces:**
- Consumes: `@rwby/design-core` workspace dep (`"*"`)
- Produces: static SvelteKit app with `@tailwindcss/vite` plugin; `app.css` = `@import 'tailwindcss'; @import '@rwby/design-core/tokens.css'; @import '@rwby/design-core/primitives.css';`; `+layout.ts` exports `const prerender = true`; landing page shows kit name + one GameCard + one Button as a smoke composition

- [ ] **Step 1: Write all scaffold files** (adapter-static, kit config with `prerender` default, dark page background `var(--ra-canvas-0)`, nav shell with links: Foundations ▸ Color/Type/Motion, Components, Patterns, Kitchen sink)

- [ ] **Step 2: Wire workspace dep and scripts** — `apps/docs` deps include `"@rwby/design-core": "*"`; root scripts run both workspaces

- [ ] **Step 3: Verify** — Run: `npm install && npm run build`
Expected: core builds, docs prerenders, exit 0

- [ ] **Step 4: Commit** — `feat: scaffold docs site consuming design-core`

---

### Task 13: Docs foundations pages

**Files:**
- Create: `apps/docs/src/routes/foundations/color/+page.svelte`, `apps/docs/src/routes/foundations/type/+page.svelte`, `apps/docs/src/routes/foundations/motion/+page.svelte`

**Interfaces:**
- Consumes: all tokens; components from index
- Produces: three pages — color: swatch grids for every token family + rarity treatment cards (glow/frame/holo demos, incl. bloody legibility); type: live scale specimens in the three faces; motion: hover/click triggers for the three keyframes

- [ ] **Step 1: Implement the three pages** (live values read from CSS vars, not hardcoded hex, so the page can never drift)

- [ ] **Step 2: Verify** — Run: `npm run build && npm run check`
Expected: exit 0, all three routes prerendered

- [ ] **Step 3: Commit** — `docs: foundations pages (color, type, motion)`

---

### Task 14: Docs components + kitchen sink

**Files:**
- Create: `apps/docs/src/routes/components/+page.svelte`, `apps/docs/src/routes/kitchen-sink/+page.svelte`

**Interfaces:**
- Consumes: every component exported from `@rwby/design-core`
- Produces: components page listing each component with a live playground (Svelte 5 state for props: variant/rarity/grimm/holo toggles); kitchen-sink page composes everything at once for eyeball regression

- [ ] **Step 1: Implement both pages**

- [ ] **Step 2: Verify** — Run: `npm run build && npm run check`
Expected: exit 0

- [ ] **Step 3: Commit** — `docs: component playground and kitchen sink`

---

### Task 15: Patterns page + README handoff + final verification

**Files:**
- Create: `apps/docs/src/routes/patterns/+page.svelte`, `README.md` (repo root)

**Interfaces:**
- Consumes: everything
- Produces: patterns page with three composed examples (market listing card with RarityBadge + LienAmount + Button; dungeon HUD with ProgressBar + StatBlock + TileGrid; profile Panel with RarityBadge + StatBlock); README carries the spec §10 handoff contract verbatim (install, import order, `rarityToColor()` mapping, migration order, GSAP easings note)

- [ ] **Step 1: Implement patterns page**

- [ ] **Step 2: Write README** with the §10 handoff contract

- [ ] **Step 3: Final verification** — Run: `npm run build && npm run check && npm run test`
Expected: all green, zero errors

- [ ] **Step 4: Commit** — `docs: patterns page and handoff README`

- [ ] **Step 5: Visual pass** — serve `apps/docs` (`npm run dev -w apps/docs`), walk every route in a browser, confirm dark-first rendering, holo shimmer on legendary, bloody-tier legibility; fix and re-verify if anything is off

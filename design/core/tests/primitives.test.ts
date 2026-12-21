import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

const here = dirname(fileURLToPath(import.meta.url));
const cssPath = join(here, '..', 'css', 'primitives.css');
const css = readFileSync(cssPath, 'utf8');

/** Extract the full CSS block starting at `selector` (brace-balanced). */
const block = (selector: string): string | null => {
  const start = css.indexOf(selector);
  if (start === -1) return null;
  let depth = 0;
  for (let i = css.indexOf('{', start); i < css.length; i++) {
    if (css[i] === '{') depth += 1;
    else if (css[i] === '}') {
      depth -= 1;
      if (depth === 0) return css.slice(start, i + 1);
    }
  }
  return null;
};

describe('css/primitives.css', () => {
  it('starts with the fonts import (single stylesheet entry)', () => {
    expect(css.split('\n')[0].trim()).toBe("@import './fonts.css';");
  });

  it('is plain CSS with no Tailwind directives', () => {
    expect(css).not.toMatch(/@tailwind|@apply/);
  });

  it('defines .ra-panel-stone with the spec §7 texture recipe', () => {
    const panel = block('.ra-panel-stone');
    expect(panel).not.toBeNull();
    expect(panel).toContain(
      'linear-gradient(180deg, var(--ra-canvas-2), var(--ra-canvas-1))'
    );
    expect(panel).toMatch(/radial-gradient\(/);
    // Radial highlight layers over the linear gradient.
    expect(panel!.indexOf('radial-gradient')).toBeLessThan(
      panel!.indexOf('linear-gradient')
    );
    expect(panel).toMatch(/border\s*:\s*1px solid var\(--ra-line\)\s*;/);
  });

  it('defines the global :focus-visible torch ring', () => {
    const focus = block(':focus-visible');
    expect(focus).not.toBeNull();
    expect(focus).toMatch(/outline\s*:\s*2px solid var\(--ra-torch\)\s*;/);
    expect(focus).toMatch(/outline-offset\s*:\s*2px\s*;/);
  });

  it('styles thin purple scrollbars (WebKit + Firefox)', () => {
    expect(css).toMatch(/::-webkit-scrollbar\s*\{/);
    const track = block('::-webkit-scrollbar-track');
    expect(track).not.toBeNull();
    expect(track).toMatch(/background\s*:\s*transparent\s*;/);
    const thumb = block('::-webkit-scrollbar-thumb');
    expect(thumb).not.toBeNull();
    expect(thumb).toContain('var(--ra-canvas-5)');
    const root = block(':root');
    expect(root).not.toBeNull();
    expect(root).toMatch(/scrollbar-width\s*:\s*thin\s*;/);
    expect(root).toMatch(
      /scrollbar-color\s*:\s*var\(--ra-canvas-5\)\s+transparent\s*;/
    );
  });

  it('ships @keyframes holo-shimmer as a background-position sweep', () => {
    const shimmer = block('@keyframes holo-shimmer');
    expect(shimmer).not.toBeNull();
    expect((shimmer!.match(/background-position/g) ?? []).length).toBeGreaterThanOrEqual(2);
  });

  it('ships @keyframes glow-pulse as box-shadow breathing', () => {
    const glow = block('@keyframes glow-pulse');
    expect(glow).not.toBeNull();
    expect((glow!.match(/box-shadow/g) ?? []).length).toBeGreaterThanOrEqual(2);
  });

  it('ships @keyframes tile-step as a translateY hop', () => {
    const tile = block('@keyframes tile-step');
    expect(tile).not.toBeNull();
    expect(tile).toMatch(/translateY\(0\)/);
    expect(tile).toMatch(/translateY\(-\d+px\)/);
  });

  it('drives the holo foil from pointer vars with no idle animation', () => {
    const holo = block('.ra-holo');
    expect(holo).not.toBeNull();
    expect(holo).not.toMatch(/animation\s*:/);
    expect(holo).toContain('var(--holo-x');
    expect(holo).toContain('var(--holo-y');
    expect(css).not.toContain('holo-sweep');
  });

  it('tilts holo cards from pointer vars', () => {
    const card = block('.ra-card');
    expect(card).not.toBeNull();
    expect(card).toContain('rotateX(var(--tilt-rot-x');
    expect(card).toContain('rotateY(var(--tilt-rot-y');
  });

  it('lights standalone cutout art with a tier tintable glow', () => {
    const cutout = block('img.ra-cutout');
    expect(cutout).not.toBeNull();
    expect(cutout).toMatch(/radial-gradient\(/);
    expect(cutout).toContain('var(--ra-art-tier, var(--ra-canvas-4))');
  });

  it('disables the tilt under reduced motion while keeping the pointer sheen', () => {
    const reduce = block('@media (prefers-reduced-motion: reduce)');
    expect(reduce).not.toBeNull();
    expect(reduce).toMatch(/\.ra-card\s*\{[^}]*transform:\s*none/);
  });
});

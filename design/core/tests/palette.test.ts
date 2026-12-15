import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { alpha, mix, palette } from '../src/lib/palette';
import { fonts } from '../src/lib/fonts';

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(join(here, '..', 'css', 'tokens.css'), 'utf8');
const root = css.match(/:root\s*\{([\s\S]*?)\n\}/)?.[1] ?? '';

const decl = (name: string) =>
  root.match(new RegExp(`--ra-${name}\\s*:\\s*([^;]+);`))?.[1].trim();

/** A token's hex value, following var() aliases. */
function resolve(name: string): string | undefined {
  const v = decl(name);
  const alias = v?.match(/^var\(--ra-([a-z0-9-]+)\)$/);
  return alias ? resolve(alias[1]) : v;
}

const kebab = (k: string) => k.replace(/([a-z])([0-9A-Z])/g, '$1-$2').toLowerCase();

describe('palette', () => {
  const derived = new Set(['dangerDim', 'dangerBright']);

  it('mirrors every hex token it names', () => {
    for (const [key, value] of Object.entries(palette)) {
      if (derived.has(key)) continue;
      expect(resolve(kebab(key)), key).toBe(value);
    }
  });

  it('derives danger-dim and danger-bright the way tokens.css does', () => {
    expect(decl('danger-dim')).toBe('color-mix(in srgb, var(--ra-team-black) 40%, var(--ra-team-red))');
    expect(decl('danger-bright')).toBe('color-mix(in srgb, var(--ra-team-white) 40%, var(--ra-team-red))');
    expect(palette.dangerDim).toBe(mix(palette.teamRed, palette.teamBlack, 0.4));
    expect(palette.dangerBright).toBe(mix(palette.teamRed, palette.teamWhite, 0.4));
  });

  it('mixes and fades', () => {
    expect(mix('#000000', '#FFFFFF', 0.5)).toBe('#808080');
    expect(mix('#E3374A', '#E3374A', 0.3)).toBe('#E3374A');
    expect(alpha('#120A1C', 0.88)).toBe('rgb(18 10 28 / 0.88)');
    expect(alpha('#fff', 0.5)).toBe('rgb(255 255 255 / 0.5)');
  });
});

describe('fonts', () => {
  it('mirrors the --ra-font-* tokens', () => {
    for (const [key, value] of Object.entries(fonts)) {
      expect(decl(`font-${key}`), key).toBe(value);
    }
  });
});

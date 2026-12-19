import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

const here = dirname(fileURLToPath(import.meta.url));
const cssPath = join(here, '..', 'css', 'tokens.css');
const css = readFileSync(cssPath, 'utf8');

const escapeRe = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

const declares = (name: string, value: string) =>
  new RegExp(`--${escapeRe(name)}\\s*:\\s*${escapeRe(value)}\\s*;`).test(css);

const declaresAny = (name: string) =>
  new RegExp(`--${escapeRe(name)}\\s*:[^;]+;`).test(css);

const themeBlock = css.match(/@theme\s*\{([\s\S]*?)\}/)?.[1] ?? null;

const canvas: Record<string, string> = {
  'canvas-0': '#120A1C',
  'canvas-1': '#1B1029',
  'canvas-2': '#241539',
  'canvas-3': '#2E1C49',
  'canvas-4': '#392258',
  'canvas-5': '#4A2E73',
  'canvas-6': '#5D3B92',
};

const ink: Record<string, string> = {
  'ink-hi': '#F2ECFA',
  ink: '#CFC3E0',
  'ink-lo': '#9C8FB5',
  'ink-faint': '#6E6288',
};

const torch: Record<string, string> = {
  'torch-dim': '#A86F1D',
  torch: '#F2A93B',
  'torch-bright': '#FFC55C',
};

const rarity: Record<string, [string, string, string]> = {
  common: ['#5C5C66', '#808080', '#B4B4BF'],
  uncommon: ['#4FA80A', '#7CFC00', '#A8FF57'],
  rare: ['#4C93B8', '#87CEEB', '#B4E3F7'],
  'very-rare': ['#9A4FC2', '#BA55D3', '#D18BE8'],
  legendary: ['#C7A414', '#FFD700', '#FFE566'],
  collector: ['#C22A2A', '#FF0000', '#FF6666'],
};

const grimm: Record<string, [string, string, string]> = {
  normal: ['#5C5C66', '#808080', '#B4B4BF'],
  abnormal: ['#1E4A14', '#285300', '#4C9E1F'],
  sparse: ['#1B1B8B', '#00008B', '#3D3DE0'],
  freaky: ['#8E1D1D', '#B22222', '#E04A4A'],
  mysterious: ['#5C1578', '#800080', '#B84DD8'],
  bloody: ['#0A0A0A', '#121212', '#3A1F1F'],
};

const teams: Record<string, string> = {
  'team-red': '#E3374A',
  'team-white': '#F5F3F7',
  'team-black': '#121016',
  'team-yellow': '#F5C542',
};

const parchment: Record<string, string> = {
  parchment: '#EDE3CE',
  'parchment-ink': '#3A2E1E',
};

const dust: Record<string, string> = {
  'dust-dim': '#3FA7B8',
  dust: '#7FE3F0',
  'dust-bright': '#C8F7FF',
};

const motion: Record<string, string> = {
  'duration-fast': '150ms',
  'duration-base': '250ms',
  'duration-slow': '350ms',
  'ease-out': 'cubic-bezier(0.22, 1, 0.36, 1)',
  'ease-spring': 'cubic-bezier(0.34, 1.56, 0.64, 1)',
};

describe('css/tokens.css', () => {
  it('defines the dungeon canvas ramp (spec §5.1)', () => {
    for (const [name, value] of Object.entries(canvas)) {
      expect(declares(`ra-${name}`, value), `--ra-${name}: ${value}`).toBe(true);
    }
    expect(declares('ra-canvas-4', '#392258')).toBe(true);
  });

  it('defines the ink ramp (spec §5.2)', () => {
    for (const [name, value] of Object.entries(ink)) {
      expect(declares(`ra-${name}`, value), `--ra-${name}: ${value}`).toBe(true);
    }
  });

  it('defines the torchlight accent ramp (spec §5.3)', () => {
    for (const [name, value] of Object.entries(torch)) {
      expect(declares(`ra-${name}`, value), `--ra-${name}: ${value}`).toBe(true);
    }
  });

  it('defines dim/core/bright triplets for all 6 character rarity tiers (spec §5.4)', () => {
    for (const [tier, [dim, core, bright]] of Object.entries(rarity)) {
      expect(declares(`ra-rarity-${tier}-dim`, dim), `dim ${tier}`).toBe(true);
      expect(declares(`ra-rarity-${tier}`, core), `core ${tier}`).toBe(true);
      expect(declares(`ra-rarity-${tier}-bright`, bright), `bright ${tier}`).toBe(true);
    }
  });

  it('defines dim/core/bright triplets for all 6 grimm rarity tiers (spec §5.5)', () => {
    for (const [tier, [dim, core, bright]] of Object.entries(grimm)) {
      expect(declares(`ra-grimm-${tier}-dim`, dim), `dim ${tier}`).toBe(true);
      expect(declares(`ra-grimm-${tier}`, core), `core ${tier}`).toBe(true);
      expect(declares(`ra-grimm-${tier}-bright`, bright), `bright ${tier}`).toBe(true);
    }
  });

  it('defines the RWBY four team colors (spec §5.6)', () => {
    for (const [name, value] of Object.entries(teams)) {
      expect(declares(`ra-${name}`, value), `--ra-${name}: ${value}`).toBe(true);
    }
  });

  it('defines the parchment inset tokens (spec §8)', () => {
    for (const [name, value] of Object.entries(parchment)) {
      expect(declares(`ra-${name}`, value), `--ra-${name}: ${value}`).toBe(true);
    }
  });

  it('defines the Dust crystal tokens (the card buff currency)', () => {
    for (const [name, value] of Object.entries(dust)) {
      expect(declares(`ra-${name}`, value), `--ra-${name}: ${value}`).toBe(true);
    }
    expect(declares('ra-dust-glow', '0 0 16px 3px rgb(127 227 240 / 45%)')).toBe(true);
  });

  it('defines glow and frame treatment vars for every character rarity tier (spec §5.7)', () => {
    for (const tier of Object.keys(rarity)) {
      expect(declaresAny(`ra-rarity-${tier}-glow`), `glow ${tier}`).toBe(true);
      expect(declaresAny(`ra-rarity-${tier}-frame`), `frame ${tier}`).toBe(true);
    }
  });

  it('defines glow and frame treatment vars for every grimm rarity tier (spec §5.7)', () => {
    for (const tier of Object.keys(grimm)) {
      expect(declaresAny(`ra-grimm-${tier}-glow`), `glow ${tier}`).toBe(true);
      expect(declaresAny(`ra-grimm-${tier}-frame`), `frame ${tier}`).toBe(true);
    }
  });

  it('gives bloody tier a glow that carries identity, not the near-black core (Review Focus 3)', () => {
    const glow = css.match(/--ra-grimm-bloody-glow\s*:\s*([^;]+);/);
    expect(glow).not.toBeNull();
    expect(glow![1]).not.toContain('#121212');
  });

  it('defines the semantic layer (spec §5.8)', () => {
    for (const name of ['surface', 'surface-raised', 'ink', 'line', 'link', 'danger', 'success']) {
      expect(declaresAny(`ra-${name}`), `--ra-${name}`).toBe(true);
    }
    expect(css).toMatch(/--ra-link\s*:\s*var\(--ra-torch\)/);
    expect(css).toMatch(/--ra-surface\s*:\s*var\(--ra-canvas-1\)/);
  });

  it('defines the font stacks (spec §6)', () => {
    for (const name of ['font-display', 'font-body', 'font-mono']) {
      expect(declaresAny(`ra-${name}`), `--ra-${name}`).toBe(true);
    }
  });

  it('defines the radius scale (spec §7)', () => {
    expect(declares('ra-radius-sm', '6px')).toBe(true);
    expect(declares('ra-radius-md', '10px')).toBe(true);
    expect(declares('ra-radius-lg', '16px')).toBe(true);
  });

  it('defines the motion tokens (spec §7)', () => {
    for (const [name, value] of Object.entries(motion)) {
      expect(declares(`ra-${name}`, value), `--ra-${name}: ${value}`).toBe(true);
    }
  });

  it('declares raw --ra-* vars in a :root block outside any @theme (Review Focus 2)', () => {
    const withoutTheme = css.replace(/@theme\s*\{[\s\S]*?\}/g, '');
    expect(withoutTheme).toMatch(/:root\s*\{/);
    expect(withoutTheme).toMatch(/--ra-canvas-0\s*:/);
    expect(withoutTheme).toMatch(/--ra-rarity-legendary\s*:/);
  });

  it('aliases every color token in a @theme block (spec §4 / §5)', () => {
    expect(themeBlock).not.toBeNull();
    const aliased = (name: string) =>
      new RegExp(`--color-${escapeRe(name)}\\s*:\\s*var\\(--ra-${escapeRe(name)}\\)`).test(
        themeBlock!,
      );

    for (const name of [...Object.keys(canvas), ...Object.keys(ink), ...Object.keys(torch), ...Object.keys(teams)]) {
      expect(aliased(name), `--color-${name}`).toBe(true);
    }
    for (const tier of Object.keys(rarity)) {
      expect(aliased(`rarity-${tier}`), `--color-rarity-${tier}`).toBe(true);
      expect(aliased(`rarity-${tier}-dim`), `--color-rarity-${tier}-dim`).toBe(true);
      expect(aliased(`rarity-${tier}-bright`), `--color-rarity-${tier}-bright`).toBe(true);
    }
    for (const tier of Object.keys(grimm)) {
      expect(aliased(`grimm-${tier}`), `--color-grimm-${tier}`).toBe(true);
      expect(aliased(`grimm-${tier}-dim`), `--color-grimm-${tier}-dim`).toBe(true);
      expect(aliased(`grimm-${tier}-bright`), `--color-grimm-${tier}-bright`).toBe(true);
    }

    expect(themeBlock).toMatch(/--color-rarity-legendary\s*:\s*var\(--ra-rarity-legendary\)/);
  });

  it('aliases the semantic color tokens in @theme', () => {
    for (const name of ['surface', 'surface-raised', 'line', 'link', 'danger', 'success']) {
      expect(
        new RegExp(`--color-${name}\\s*:\\s*var\\(--ra-${name}\\)`).test(themeBlock!),
        `--color-${name}`,
      ).toBe(true);
    }
  });

  it('aliases the font stacks in @theme', () => {
    for (const name of ['display', 'body', 'mono']) {
      expect(
        new RegExp(`--font-${name}\\s*:\\s*var\\(--ra-font-${name}\\)`).test(themeBlock!),
        `--font-${name}`,
      ).toBe(true);
    }
  });
});

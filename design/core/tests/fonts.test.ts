import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

const here = dirname(fileURLToPath(import.meta.url));
const coreDir = resolve(here, '..');
const fontsDir = join(coreDir, 'fonts');
const cssPath = join(coreDir, 'css', 'fonts.css');

const CANONICAL = [
  'chakra-petch-600-latin.woff2',
  'chakra-petch-700-latin.woff2',
  'sora-400-latin.woff2',
  'sora-600-latin.woff2',
  'jetbrains-mono-500-latin.woff2',
] as const;

describe('vendored fonts', () => {
  it('contains exactly the 5 canonical woff2 files plus the OFL license', () => {
    const files = readdirSync(fontsDir).filter((f) =>
      statSync(join(fontsDir, f)).isFile()
    );
    // OFL.txt is the SIL Open Font License 1.1 required alongside the fonts.
    expect(files.sort()).toEqual([...CANONICAL, 'OFL.txt'].sort());
    expect(
      readFileSync(join(fontsDir, 'OFL.txt'), 'utf8')
    ).toContain('SIL OPEN FONT LICENSE Version 1.1');
    for (const name of CANONICAL) {
      const bytes = readFileSync(join(fontsDir, name));
      // woff2 magic: 'wOF2'
      expect(bytes.subarray(0, 4).toString('ascii')).toBe('wOF2');
      expect(bytes.length).toBeGreaterThan(1000);
    }
  });

  it('css/fonts.css declares 5 @font-face blocks with resolvable src paths', () => {
    const css = readFileSync(cssPath, 'utf8');
    const blocks = css.match(/@font-face\s*\{[\s\S]*?\}/g) ?? [];
    expect(blocks).toHaveLength(5);

    for (const block of blocks) {
      expect(block).toContain('font-display: swap');
      expect(block).toContain('unicode-range:');
      const src = block.match(/url\(([^)]+)\)/)?.[1]?.trim().replace(/^['"]|['"]$/g, '');
      expect(src, 'every @font-face must have a src url').toBeTruthy();
      if (!src) continue;
      const resolved = resolve(coreDir, 'css', src);
      expect(existsSync(resolved), `src resolves: ${src}`).toBe(true);
    }

    // Each canonical file is referenced exactly once.
    for (const name of CANONICAL) {
      const refs = blocks.filter((b) => b.includes(name));
      expect(refs, `${name} referenced`).toHaveLength(1);
    }

    // All five families/weights are covered.
    const families = new Set(
      blocks.map((b) => b.match(/font-family:\s*['"]([^'"]+)['"]/)?.[1])
    );
    expect(families).toEqual(
      new Set(['Chakra Petch', 'Sora', 'JetBrains Mono'])
    );
    const weights = blocks
      .map((b) => b.match(/font-weight:\s*(\d{3})/)?.[1])
      .sort();
    expect(weights).toEqual(['400', '500', '600', '600', '700']);
  });
});

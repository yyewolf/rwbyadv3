import { execSync } from 'node:child_process';
import { existsSync, readFileSync, rmSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterAll, describe, expect, it } from 'vitest';

const here = dirname(fileURLToPath(import.meta.url));
const pkgRoot = join(here, '..');
const outputPath = join(pkgRoot, 'tests', 'fixtures', 'tw.out.css');

afterAll(() => {
  if (existsSync(outputPath)) rmSync(outputPath);
});

describe('tailwind dual consumption of tokens', () => {
  it(
    'compiles tailwindcss + tokens.css and generates the alias utilities',
    { timeout: 120_000 },
    () => {
      execSync(
        'npx @tailwindcss/cli -i tests/fixtures/tw.css -o tests/fixtures/tw.out.css --content tests/fixtures/probe.html',
        { cwd: pkgRoot },
      );

      const compiled = readFileSync(outputPath, 'utf8');
      expect(compiled).toContain('.bg-rarity-legendary');
      expect(compiled).toContain('--color-rarity-legendary');
      // Framework-agnostic --ra-* vars from the plain :root block must survive
      // the Tailwind pipeline — that is the dual-consumption contract.
      expect(compiled).toContain('--ra-canvas-0');
    },
  );
});

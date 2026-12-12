import { execSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmdirSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterAll, describe, expect, it } from 'vitest';

const here = dirname(fileURLToPath(import.meta.url));
const pkgRoot = join(here, '..');
const outputPath = join(pkgRoot, 'tests', 'fixtures', 'tw.out.css');
const require = createRequire(import.meta.url);
const tailwindCli = join(dirname(require.resolve('@tailwindcss/cli/package.json')), 'dist', 'index.mjs');
const tailwindIndexCss = join(dirname(require.resolve('tailwindcss/package.json')), 'index.css');

// A consumer project lives outside this package, so Tailwind's automatic
// content detection never sees the component sources: only tokens.css's
// @source can register them.
const consumerDir = mkdtempSync(join(tmpdir(), 'ra-consumer-'));
const consumerInput = join(consumerDir, 'app.css');
const consumerOutput = join(consumerDir, 'out.css');

afterAll(() => {
  for (const file of [outputPath, consumerInput, consumerOutput]) {
    if (existsSync(file)) rmSync(file);
  }
  rmdirSync(consumerDir);
});

describe('tailwind dual consumption of tokens', () => {
  it(
    'compiles tailwindcss + tokens.css and generates the alias utilities',
    { timeout: 60_000 },
    () => {
      execSync(
        'npx @tailwindcss/cli -i tests/fixtures/tw.css -o tests/fixtures/tw.out.css --content tests/fixtures/probe.html',
        { cwd: pkgRoot, stdio: 'pipe' },
      );

      const compiled = readFileSync(outputPath, 'utf8');
      expect(compiled).toContain('.bg-rarity-legendary');
      expect(compiled).toContain('--color-rarity-legendary');
      // Framework-agnostic --ra-* vars from the plain :root block must survive
      // the Tailwind pipeline — that is the dual-consumption contract.
      expect(compiled).toContain('--ra-canvas-0');
    },
  );

  it(
    'generates the utilities used inside components for a consumer outside the package',
    { timeout: 60_000 },
    () => {
      writeFileSync(
        consumerInput,
        `@import '${tailwindIndexCss}';\n@import '${join(pkgRoot, 'css', 'tokens.css')}';\n`,
      );
      execSync(`node '${tailwindCli}' -i '${consumerInput}' -o '${consumerOutput}'`, {
        cwd: consumerDir,
        stdio: 'pipe',
      });

      const compiled = readFileSync(consumerOutput, 'utf8');
      // TileGrid's cells and Panel's padding exist only in component markup.
      expect(compiled).toContain('.aspect-square');
      expect(compiled).toContain('.p-5');
    },
  );
});

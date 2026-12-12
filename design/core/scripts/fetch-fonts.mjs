// Fetches the vendored OFL woff2 fonts from Google Fonts — the latin subset
// for every face, plus the latin-ext subset for JetBrains Mono 500 (it alone
// must cover Ⱡ, U+2C60) — and emits css/fonts.css. Idempotent: re-running
// overwrites the same outputs.
// Exits non-zero if any download fails or the css2 response shape changes.
import { mkdir, writeFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const coreDir = join(here, '..');
const fontsDir = join(coreDir, 'fonts');
const cssOutPath = join(coreDir, 'css', 'fonts.css');

const CSS2_URL =
  'https://fonts.googleapis.com/css2?family=Chakra+Petch:wght@600;700&family=Sora:wght@400;600&family=JetBrains+Mono:wght@500&display=swap';

// woff2-capable UA so Google serves woff2 with unicode-range subsets.
const USER_AGENT =
  'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36';

const slugify = (family) =>
  family.toLowerCase().replace(/\s+/g, '-');

async function fetchText(url) {
  const res = await fetch(url, {
    headers: { 'User-Agent': USER_AGENT },
    signal: AbortSignal.timeout(30_000),
  });
  if (!res.ok) {
    throw new Error(`GET ${url} failed: HTTP ${res.status} ${res.statusText}`);
  }
  return res.text();
}

async function fetchBytes(url) {
  const res = await fetch(url, {
    headers: { 'User-Agent': USER_AGENT },
    signal: AbortSignal.timeout(60_000),
  });
  if (!res.ok) {
    throw new Error(`GET ${url} failed: HTTP ${res.status} ${res.statusText}`);
  }
  return new Uint8Array(await res.arrayBuffer());
}

function fail(message) {
  throw new Error(`fetch-fonts: css2 response shape changed or invalid: ${message}`);
}

function parseLatinBlocks(css) {
  const blocks = [];
  const re = /@font-face\s*\{/g;
  let match;
  while ((match = re.exec(css)) !== null) {
    const start = match.index;
    const openBrace = css.indexOf('{', start);
    let depth = 1;
    let end = openBrace;
    while (depth > 0 && end < css.length - 1) {
      end += 1;
      if (css[end] === '{') depth += 1;
      else if (css[end] === '}') depth -= 1;
    }
    if (depth !== 0) fail('unbalanced @font-face braces');
    const body = css.slice(start, end + 1);
    const before = css.slice(0, start);
    const subset = before.match(/\/\*\s*([^*]+?)\s*\*\/\s*$/)?.[1] ?? null;
    blocks.push({ body, subset });
  }
  if (blocks.length === 0) fail('no @font-face blocks found');
  const latin = blocks.filter(
    (b) => b.subset === 'latin' || b.subset === 'latin-ext',
  );
  if (latin.length === 0) fail('no /* latin */ subset blocks found');
  return latin;
}

function extractFace(body, subset) {
  const family = body.match(/font-family:\s*['"]([^'"]+)['"]/)?.[1];
  const weight = body.match(/font-weight:\s*(\d{3})/)?.[1];
  const url = body.match(/src:\s*url\(([^)]+)\)/)?.[1]?.trim();
  if (!family) fail('block missing font-family');
  if (!weight) fail(`block for ${family} missing font-weight`);
  if (!url || !url.startsWith('https://fonts.gstatic.com/')) {
    fail(`block for ${family} ${weight} has unexpected src url: ${url}`);
  }
  if (!body.includes("format('woff2')")) {
    fail(`block for ${family} ${weight} is not woff2`);
  }
  if (!body.includes('font-display: swap')) {
    fail(`block for ${family} ${weight} missing font-display: swap`);
  }
  if (!body.includes('unicode-range:')) {
    fail(`block for ${family} ${weight} missing unicode-range`);
  }
  const name = `${slugify(family)}-${weight}-${subset}.woff2`;
  return { family, weight, subset, url, name, body };
}

async function main() {
  const css = await fetchText(CSS2_URL);
  const subsetBlocks = parseLatinBlocks(css);
  // Latin for every face; latin-ext only for JetBrains Mono 500 (Ⱡ, U+2C60).
  const faces = subsetBlocks
    .map((b) => extractFace(b.body, b.subset))
    .filter(
      (f) =>
        f.subset === 'latin' ||
        (f.subset === 'latin-ext' &&
          f.family === 'JetBrains Mono' &&
          f.weight === '500'),
    );

  const expected = [
    'chakra-petch-600-latin.woff2',
    'chakra-petch-700-latin.woff2',
    'sora-400-latin.woff2',
    'sora-600-latin.woff2',
    'jetbrains-mono-500-latin.woff2',
    'jetbrains-mono-500-latin-ext.woff2',
  ];
  const got = faces.map((f) => f.name).sort();
  const want = [...expected].sort();
  if (got.length !== want.length || !got.every((n, i) => n === want[i])) {
    fail(`expected faces ${want.join(', ')} but got ${got.join(', ')}`);
  }

  await mkdir(fontsDir, { recursive: true });
  await Promise.all(
    faces.map(async (face) => {
      const bytes = await fetchBytes(face.url);
      if (bytes.length < 1000) {
        throw new Error(`download for ${face.name} too small (${bytes.length} bytes)`);
      }
      const magic = Buffer.from(bytes.subarray(0, 4)).toString('ascii');
      if (magic !== 'wOF2') {
        throw new Error(`download for ${face.name} is not a woff2 file (magic ${magic})`);
      }
      await writeFile(join(fontsDir, face.name), bytes);
      console.log(`fetched ${face.name} (${bytes.length} bytes)`);
    })
  );

  const out = faces.map((face) => {
    const block = face.body.replace(
      /src:\s*url\([^)]+\)/,
      `src: url(../fonts/${face.name})`
    );
    return block;
  });

  await mkdir(dirname(cssOutPath), { recursive: true });
  await writeFile(
    cssOutPath,
    `/* Generated by scripts/fetch-fonts.mjs — OFL fonts vendored from Google Fonts. Do not edit by hand. */\n\n${out.join('\n\n')}\n`
  );
  console.log(`wrote ${cssOutPath} with ${out.length} @font-face blocks`);
}

main().catch((err) => {
  console.error(err instanceof Error ? err.message : err);
  process.exit(1);
});

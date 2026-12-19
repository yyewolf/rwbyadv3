// Dev-only stand-in for the Go CDN (web/cdn): the dev server answers
// /cdn/cards/** from the repo's card art and /cdn/sfx/** from the sound set,
// so preview routes show real art and play sound without the backend.
import { readFile, stat } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import type { Plugin } from 'vite';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const cardsDir = path.join(root, 'cards', 'img');
const sfxDir = path.join(root, 'media', 'sfx');

const types: Record<string, string> = {
	'.webp': 'image/webp',
	'.png': 'image/png',
	'.gif': 'image/gif',
	'.json': 'application/json',
	'.mp3': 'audio/mpeg',
	'.ogg': 'audio/ogg'
};

async function isFile(p: string): Promise<boolean> {
	try {
		return (await stat(p)).isFile();
	} catch {
		return false;
	}
}

/** The file under base a request path names, or null when it escapes base. */
function inside(base: string, rel: string): string | null {
	const p = path.resolve(base, '.' + path.posix.normalize('/' + rel));
	return p === base || p.startsWith(base + path.sep) ? p : null;
}

/** Card art like web/cdn/cards.go: a variant without its own image gets the
 * nearest one up its folders. */
async function cardFile(rel: string): Promise<string | null> {
	const file = inside(cardsDir, rel);
	if (!file) return null;
	const name = path.basename(file);
	for (let dir = path.dirname(file); dir.startsWith(cardsDir); dir = path.dirname(dir)) {
		const candidate = path.join(dir, name);
		if (await isFile(candidate)) return candidate;
		if (dir === cardsDir) break;
	}
	return null;
}

export function devCdn(): Plugin {
	return {
		name: 'rwby-dev-cdn',
		apply: 'serve',
		configureServer(server) {
			server.middlewares.use(async (req, res, next) => {
				const url = decodeURIComponent((req.url ?? '').split('?')[0]);
				let file: string | null = null;
				if (url.startsWith('/cdn/cards/')) {
					file = await cardFile(url.slice('/cdn/cards/'.length));
				} else if (url.startsWith('/cdn/sfx/')) {
					const p = inside(sfxDir, url.slice('/cdn/sfx/'.length));
					file = p && (await isFile(p)) ? p : null;
				} else {
					return next();
				}
				if (!file) {
					res.statusCode = 404;
					return res.end();
				}
				res.setHeader('Content-Type', types[path.extname(file)] ?? 'application/octet-stream');
				res.setHeader('Cache-Control', 'no-cache');
				res.end(await readFile(file));
			});
		}
	};
}

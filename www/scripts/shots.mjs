// Screenshot harness: serves the built www/ (run `npm run build -w www`
// first), opens every page in headless Chromium at desktop and mobile sizes,
// answers /apis/** from scripts/fixtures/ and /cdn/cards/** from the real
// card art, and writes PNGs into scripts/shots/ (gitignored).
//
// Usage: npm run shots -w www
import { createRequire } from 'node:module';
import { existsSync, mkdirSync, readdirSync, rmSync, statSync } from 'node:fs';
import { readFile } from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const WWW = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const BUILD = path.join(WWW, 'build');
const FIXTURES = path.join(WWW, 'scripts', 'fixtures');
const SHOTS = path.join(WWW, 'scripts', 'shots');
const REPO = path.resolve(WWW, '..');
const ART = path.join(REPO, 'design', 'docs', 'static', 'art', 'cards');
const CARD_IMGS = path.join(REPO, 'cards', 'img');

const PAGES = [
	{ name: 'home', url: '/', migrated: true },
	{ name: 'landing-discord', url: '/landing/discord/', migrated: true },
	{ name: 'landing-error', url: '/landing/error/?error=market_error', migrated: true },
	{ name: 'market', url: '/market/', migrated: true },
	{ name: 'market-listings', url: '/market/listings/', migrated: true },
	{ name: 'market-auctions', url: '/market/auctions/', migrated: true },
	{
		name: 'trade',
		url: '/trade/?playerId=220000000000000012&playerName=Yang%20Fan',
		migrated: true
	},
	{ name: 'stats', url: '/stats/', migrated: true },
	{ name: 'tos', url: '/tos/', migrated: true },
	{ name: 'privacy', url: '/privacy/', migrated: true },
	{ name: 'docs', url: '/docs/', migrated: true },
	{ name: 'docs-start', url: '/docs/start/', migrated: true },
	{ name: 'docs-cards', url: '/docs/cards/', migrated: true },
	{ name: 'docs-dungeons', url: '/docs/dungeons/', migrated: true },
	{ name: 'docs-duels', url: '/docs/duels/', migrated: true },
	{ name: 'docs-arena', url: '/docs/arena/', migrated: true },
	{ name: 'docs-grimm', url: '/docs/grimm/', migrated: true },
	{ name: 'docs-forge', url: '/docs/forge/', migrated: true },
	{ name: 'docs-trades', url: '/docs/trades/', migrated: true },
	{ name: 'docs-market', url: '/docs/market/', migrated: true },
	{ name: 'docs-commands', url: '/docs/commands/', migrated: true },
	{ name: 'dungeons', url: '/dungeons/' },
	{ name: 'admin-manage', url: '/admin/', migrated: true },
	{ name: 'admin-everyone', url: '/admin/everyone/', migrated: true },
	{
		name: 'admin-manage-player',
		url: '/admin/?player=220000000000000003',
		migrated: true
	},
	{
		name: 'admin-overview',
		url: '/admin/monitoring/',
		migrated: true
	},
	{ name: 'admin-economy', url: '/admin/monitoring/economy/', migrated: true },
	{ name: 'admin-alts', url: '/admin/monitoring/alts/', migrated: true },
	{ name: 'admin-players', url: '/admin/monitoring/players/', migrated: true },
	{
		name: 'admin-player',
		url: '/admin/monitoring/players/?id=220000000000000003',
		migrated: true
	},
	{ name: 'admin-activity', url: '/admin/monitoring/activity/', migrated: true },
	{ name: 'admin-cards', url: '/admin/monitoring/cards/', migrated: true },
	{ name: 'admin-market', url: '/admin/monitoring/market/', migrated: true },
	{ name: 'admin-health', url: '/admin/monitoring/health/', migrated: true },
	{
		name: 'admin-events',
		url: '/admin/monitoring/events/?kind=liens.change',
		migrated: true
	},
	// Same overview page with the /me fixture answering isAdmin: false, so
	// the layout renders the "not allowed" state a non-admin sees.
	{
		name: 'admin-forbidden',
		url: '/admin/monitoring/',
		migrated: true,
		forbidden: true
	}
];

const VIEWPORTS = [
	{ name: '1440x900', width: 1440, height: 900, deviceScaleFactor: 2 },
	{ name: '390x844', width: 390, height: 844, deviceScaleFactor: 1 }
];

// design/docs art for card types the repo has no generated icon for.
const ART_ALIASES = {
	yang: 'yang-xiao-long',
	weiss: 'weiss-schnee',
	blake: 'blake-belladonna',
	jaune: 'jaune-arc',
	pyrrha: 'pyrrha-nikos',
	penny: 'penny-polendina',
	qrow: 'qrow-branwen',
	beowolf: 'beowolf',
	nevermore: 'nevermore',
	'queen-lancer': 'queen-lancer'
};

// ---------------------------------------------------------------------------
// Playwright: use the package from node_modules when present, else one from
// the npx cache whose Chromium build is already installed. Never downloads.
async function loadPlaywright() {
	const require = createRequire(import.meta.url);
	try {
		return await import('playwright');
	} catch {}

	const home = process.env.HOME ?? process.env.USERPROFILE;
	const cache = path.join(home, '.npm', '_npx');
	const browsers = path.join(home, '.cache', 'ms-playwright');
	for (const dir of existsSync(cache) ? readdirSync(cache) : []) {
		const pkg = path.join(cache, dir, 'node_modules', 'playwright');
		if (!existsSync(path.join(pkg, 'package.json'))) continue;
		let revision;
		try {
			const spec = JSON.parse(
				await readFile(path.join(pkg, '..', 'playwright-core', 'browsers.json'))
			);
			revision = spec.browsers.find((b) => b.name === 'chromium')?.revision;
		} catch {
			continue;
		}
		if (revision && existsSync(path.join(browsers, `chromium-${revision}`))) {
			return await import(pathToFileURL(path.join(pkg, 'index.mjs')).href);
		}
		// A headless-only install: the harness only ever launches headless,
		// so the headless shell build alone is enough.
		if (revision && existsSync(path.join(browsers, `chromium_headless_shell-${revision}`))) {
			return await import(pathToFileURL(path.join(pkg, 'index.mjs')).href);
		}
	}
	throw new Error('No playwright found in node_modules or npx cache with an installed Chromium');
}

// ---------------------------------------------------------------------------
// Fixture loading: resolve {"$ref": "<key>"} against cards.json and expand
// {{±<n><s|m|h|d>}} timestamp templates.
const cards = parseFixture(await readFile(path.join(FIXTURES, 'cards.json'), 'utf8'));

// Fixtures are JSON with leading // documentation comments, which JSON.parse
// rejects: drop comment-only lines before parsing.
function parseFixture(text) {
	const stripped = text
		.split('\n')
		.filter((line) => !line.trim().startsWith('//'))
		.join('\n');
	return JSON.parse(stripped);
}

function resolveRefs(value, seen = new Set()) {
	if (Array.isArray(value)) return value.map((v) => resolveRefs(v, seen));
	if (value && typeof value === 'object') {
		const keys = Object.keys(value);
		if (keys.length === 1 && keys[0] === '$ref') {
			const ref = value.$ref;
			if (seen.has(ref)) throw new Error(`circular $ref ${ref}`);
			return resolveRefs(cards[ref], new Set([...seen, ref]));
		}
		return Object.fromEntries(keys.map((k) => [k, resolveRefs(value[k], seen)]));
	}
	return value;
}

function expandTimestamps(value) {
	if (typeof value === 'string') {
		return value.replace(/\{\{([+-])(\d+)([smhd])\}\}/g, (_, sign, n, unit) => {
			const ms = Number(n) * { s: 1e3, m: 6e4, h: 36e5, d: 864e5 }[unit];
			return new Date(Date.now() + (sign === '+' ? ms : -ms)).toISOString();
		});
	}
	if (Array.isArray(value)) return value.map(expandTimestamps);
	if (value && typeof value === 'object') {
		return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, expandTimestamps(v)]));
	}
	return value;
}

async function fixture(name) {
	const raw = parseFixture(await readFile(path.join(FIXTURES, name), 'utf8'));
	return expandTimestamps(resolveRefs(raw));
}

const json = (body, status = 200) => ({
	status,
	contentType: 'application/json',
	body: JSON.stringify(body)
});

const notFound = (url) =>
	json(
		{ meta: { success: false }, error: { code: 'NOT_FOUND', message: `No fixture for ${url}` } },
		404
	);

// Whether the current page visit is a non-admin: the admin layout reads it
// from /me and renders the "not allowed" state. Pages run one at a time, so
// a module flag set around each goto is enough.
let adminForbidden = false;

function cardArtFile(cardType) {
	// Real generated art from the repo first: cards/img/<type>/icon.webp.
	const real = path.join(CARD_IMGS, cardType, 'icon.webp');
	if (existsSync(real)) return real;
	const alias = ART_ALIASES[cardType.split('/')[0]];
	if (alias) {
		const file = path.join(ART, `${alias}.webp`);
		if (existsSync(file)) return file;
	}
	return null;
}

async function routeApi(route, url) {
	const { pathname, searchParams } = new URL(url);
	if (pathname === '/apis/admin/options') {
		return route.fulfill(json(await fixture('admin-options.json')));
	}
	if (/^\/apis\/admin\/players\/\d+\/account$/.test(pathname)) {
		return route.fulfill(json(await fixture('admin-account.json')));
	}
	if (pathname === '/apis/admin/everyone') {
		return route.fulfill(json({ meta: { success: true }, data: { id: 'gift', players: 4213 } }));
	}
	if (pathname.startsWith('/apis/admin/monitoring/')) {
		return routeAdmin(route, pathname);
	}
	if (pathname === '/apis/market/sse') {
		// Keep the client happy and quiet: reconnect no sooner than a minute.
		return route.fulfill({
			status: 200,
			contentType: 'text/event-stream',
			body: 'retry: 60000\n\n'
		});
	}
	if (pathname === '/apis/stats/sse') {
		// One snapshot with the full 24-card wall, then quiet: the retry keeps
		// the page from hammering while the shot settles.
		const snapshot = await fixture('stats-snapshot.json');
		return route.fulfill({
			status: 200,
			contentType: 'text/event-stream',
			body: `retry: 60000\n\nevent: snapshot\ndata: ${JSON.stringify(snapshot)}\n\n`
		});
	}
	if (pathname === '/apis/stats/pulls') {
		// One older page, then the end: the first 12 pulls again, renamed.
		const { pulls } = await fixture('stats-snapshot.json');
		const older = pulls.slice(0, 12).map((pull) => ({ ...pull, key: `older-${pull.key}` }));
		return route.fulfill(json({ pulls: older, more: false }));
	}
	if (pathname === '/apis/market/latest/listings') {
		return route.fulfill(json(await fixture('latest-listings.json')));
	}
	if (pathname === '/apis/market/latest/auctions') {
		return route.fulfill(json(await fixture('latest-auctions.json')));
	}
	if (pathname === '/apis/market/listings') {
		const page = searchParams.get('p') === '2' ? 'listings-p2.json' : 'listings-p1.json';
		return route.fulfill(json(await fixture(page)));
	}
	if (pathname === '/apis/market/auctions') {
		return route.fulfill(json(await fixture('auctions-p1.json')));
	}
	if (pathname === '/apis/trades/self/cards') {
		return route.fulfill(json(await fixture('self-cards.json')));
	}
	const tradeCards = pathname.match(/^\/apis\/trades\/[^/]+\/cards$/);
	if (tradeCards) {
		return route.fulfill(json(await fixture('player-cards.json')));
	}
	const tradePost = pathname.match(/^\/apis\/trades\/[^/]+$/);
	if (tradePost) {
		return route.fulfill(json(await fixture('trade-created.json')));
	}
	console.warn(`[shots] no fixture for ${pathname}${searchParams}`);
	return route.fulfill(notFound(pathname));
}

// The admin monitoring API: every endpoint answers from its fixture, and
// /me answers isAdmin: false when the visit is the forbidden variant.
const ADMIN_FIXTURES = {
	overview: 'admin-overview.json',
	economy: 'admin-economy.json',
	alts: 'admin-alts.json',
	players: 'admin-players.json',
	activity: 'admin-activity.json',
	cards: 'admin-cards.json',
	market: 'admin-market.json',
	health: 'admin-health.json',
	events: 'admin-events.json'
};

async function routeAdmin(route, pathname) {
	if (adminForbidden && pathname === '/apis/admin/monitoring/me') {
		return route.fulfill(json({ meta: { success: true }, data: { isAdmin: false } }));
	}
	const tail = pathname.slice('/apis/admin/monitoring/'.length);
	if (tail === 'me') {
		return route.fulfill(json(await fixture('admin-me.json')));
	}
	if (ADMIN_FIXTURES[tail]) {
		return route.fulfill(json(await fixture(ADMIN_FIXTURES[tail])));
	}
	const player = tail.match(/^players\/(.+)$/);
	if (player) {
		return route.fulfill(json(await fixture('admin-player.json')));
	}
	console.warn(`[shots] no admin fixture for ${pathname}`);
	return route.fulfill(notFound(pathname));
}

async function routeCdn(route, url) {
	const { pathname } = new URL(url);
	const match = pathname.match(/^\/cdn\/cards\/(.+)\/icon\.webp$/);
	if (match) {
		const file = cardArtFile(decodeURIComponent(match[1]));
		if (file) {
			return route.fulfill({
				status: 200,
				contentType: 'image/webp',
				body: await readFile(file)
			});
		}
	}
	console.warn(`[shots] no art for ${pathname}`);
	return route.fulfill({ status: 404, body: '' });
}

// ---------------------------------------------------------------------------
// Tiny static server for the adapter-static output. trailingSlash is "always",
// so directory URLs end in "/" and map to <dir>/index.html.
const MIME = {
	'.html': 'text/html; charset=utf-8',
	'.js': 'text/javascript',
	'.mjs': 'text/javascript',
	'.css': 'text/css',
	'.json': 'application/json',
	'.webp': 'image/webp',
	'.png': 'image/png',
	'.svg': 'image/svg+xml',
	'.woff2': 'font/woff2',
	'.ico': 'image/x-icon',
	'.txt': 'text/plain'
};

function serveStatic(root) {
	const server = http.createServer(async (req, res) => {
		try {
			const { pathname } = new URL(req.url, 'http://localhost');
			let file = path.normalize(path.join(root, decodeURIComponent(pathname)));
			if (!file.startsWith(root)) {
				res.writeHead(403).end();
				return;
			}
			if (statSyncSafe(file)?.isDirectory()) {
				if (!pathname.endsWith('/')) {
					res.writeHead(308, { Location: `${pathname}/` }).end();
					return;
				}
				file = path.join(file, 'index.html');
			}
			if (!existsSync(file) || !statSync(file).isFile()) {
				res.writeHead(404, { 'Content-Type': 'text/plain' }).end('not found');
				return;
			}
			res.writeHead(200, {
				'Content-Type': MIME[path.extname(file)] ?? 'application/octet-stream'
			});
			res.end(await readFile(file));
		} catch (err) {
			res.writeHead(500, { 'Content-Type': 'text/plain' }).end(String(err));
		}
	});
	return new Promise((resolve) => {
		server.listen(0, '127.0.0.1', () => resolve({ server, port: server.address().port }));
	});
}

function statSyncSafe(file) {
	try {
		return statSync(file);
	} catch {
		return null;
	}
}

// Per-page structural expectations, so the harness "looks" beyond colors:
// the kit components a page must render and the behaviour it must keep.
const EXPECTATIONS = {
	home: async (page) => {
		const facts = await page.evaluate(() => {
			const visible = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
			return {
				cards: [...document.querySelectorAll('.ra-card')].filter(visible).length,
				cardArt: [...document.querySelectorAll('.ra-card img')]
					.filter((img) => visible(img))
					.every((img) => img.complete && img.naturalWidth > 0),
				invite: document.querySelector(`a[href="/invite"]`)?.getAttribute('href') ?? null,
				marketCta: [...document.querySelectorAll('a')].some((a) =>
					a.getAttribute('href')?.startsWith('/market/listings')
				),
				dungeonCta: [...document.querySelectorAll('a')].some((a) =>
					a.getAttribute('href')?.startsWith('/dungeons')
				),
				featurePanels: [...document.querySelectorAll('.ra-panel')].filter(visible).length
			};
		});
		if (facts.cards !== 4) throw new Error(`expected 4 hero GameCards, got ${facts.cards}`);
		if (!facts.cardArt) throw new Error('a hero card is missing its art');
		if (!facts.invite?.startsWith('/invite')) {
			throw new Error(`invite link wrong: ${facts.invite}`);
		}
		if (!facts.marketCta) throw new Error('no market CTA');
		if (!facts.dungeonCta) throw new Error('no dungeons CTA');
		if (facts.featurePanels !== 6)
			throw new Error(`expected 6 feature panels, got ${facts.featurePanels}`);
	},
	'landing-discord': async (page) => {
		const text = (await page.evaluate(() => document.body.innerText)).toLowerCase();
		for (const needle of ['return to discord', 'open discord', 'close window']) {
			if (!text.includes(needle)) throw new Error(`missing text: ${needle}`);
		}
	},
	'landing-error': async (page) => {
		const text = (await page.evaluate(() => document.body.innerText)).toLowerCase();
		for (const needle of ['404', 'market item not found', 'return to home']) {
			if (!text.includes(needle)) throw new Error(`missing text: ${needle}`);
		}
	},
	market: async (page) => {
		const facts = await page.evaluate(() => {
			const vis = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
			return {
				cards: [...document.querySelectorAll('.ra-card')].filter(vis).length,
				lien: document.body.innerText.includes('Ⱡ'),
				nav: [...document.querySelectorAll('nav a')].map((a) => a.textContent.trim()),
				heroBadge: [...document.querySelectorAll('h1 ~ *, h1 + *')].some((el) =>
					el.textContent.includes('Collector')
				),
				deadLinks: [...document.querySelectorAll('footer a')]
					.map((a) => a.getAttribute('href'))
					.filter((href) => href?.startsWith('/') && !['/market/', '/'].includes(href))
			};
		});
		if (facts.cards < 8) throw new Error(`expected featured cards, got ${facts.cards}`);
		if (!facts.lien) throw new Error('no Lien prices');
		for (const link of ['Home', 'Listings', 'Auctions']) {
			if (!facts.nav.includes(link)) throw new Error(`nav missing ${link}`);
		}
		if (facts.heroBadge) throw new Error('hero badge is back');
		if (facts.deadLinks.length) throw new Error(`dead footer links: ${facts.deadLinks}`);
	},
	'market-listings': async (page) => {
		const cards = await page.evaluate(() => {
			const vis = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
			return [...document.querySelectorAll('.ra-card')].filter(vis).length;
		});
		if (cards < 5) throw new Error(`expected listing cards, got ${cards}`);

		// The purchase modal must open on click and close on Escape.
		await page.evaluate(() => {
			const button = [...document.querySelectorAll('button')].filter(
				(b) => b.textContent.includes('Purchase') && !b.disabled
			)[0];
			button?.click();
		});
		await page.waitForSelector('.ra-modal', { timeout: 3000 });
		const modal = await page.evaluate(() => {
			const vis = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
			const modal = [...document.querySelectorAll('.ra-modal')].filter(vis)[0];
			return {
				card: !!modal?.querySelector('.ra-card'),
				lien: modal?.textContent.includes('Ⱡ'),
				buttons: [...(modal?.querySelectorAll('button') ?? [])].map((b) => b.textContent.trim())
			};
		});
		if (!modal.card) throw new Error('purchase modal has no card');
		if (!modal.lien) throw new Error('purchase modal has no price');
		if (!modal.buttons.some((b) => /purchase/i.test(b))) {
			throw new Error(`purchase modal buttons wrong: ${modal.buttons}`);
		}
		await page.keyboard.press('Escape');
		await page.waitForTimeout(300);
		const closed = await page.evaluate(() => !document.querySelector('.ra-modal-backdrop'));
		if (!closed) throw new Error('purchase modal did not close on Escape');

		// Cards in a row share one height with the action pinned to the bottom.
		const heights = await page.evaluate(() => {
			const vis = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
			return [...document.querySelectorAll('#listing-grid .ra-panel')]
				.filter(vis)
				.map((p) => p.getBoundingClientRect().height);
		});
		if (heights.length > 1 && Math.max(...heights) - Math.min(...heights) > 2) {
			throw new Error(`listing card heights differ: ${heights.map((h) => Math.round(h))}`);
		}
	},
	'market-auctions': async (page) => {
		const facts = await page.evaluate(() => {
			const vis = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
			return {
				cards: [...document.querySelectorAll('.ra-card')].filter(vis).length,
				bidButtons: [...document.querySelectorAll('button')].filter(
					(b) => b.textContent.includes('Place Bid') && !b.disabled
				).length,
				filters: ['min-price', 'max-price', 'sort-by'].map((id) => !!document.getElementById(id))
			};
		});
		if (facts.cards < 4) throw new Error(`expected auction cards, got ${facts.cards}`);
		if (facts.bidButtons < 1) throw new Error('no Place Bid button');
		if (facts.filters.some((present) => !present)) throw new Error('filter inputs missing');

		// Compact one-line countdown and equal card heights.
		const timer = await page.evaluate(() => {
			const vis = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
			const badge = [...document.querySelectorAll('div')].filter(
				(el) => vis(el) && /^\d+[d hm]+/.test(el.textContent.trim()) && el.textContent.length < 10
			)[0];
			return badge ? badge.textContent.trim() : null;
		});
		if (!timer || !/^(Loading|\d+d \d+h|\d+h \d+m|\d+m \d+s|Ended)$/.test(timer)) {
			throw new Error(`countdown not compact: ${timer}`);
		}
		const heights = await page.evaluate(() => {
			const vis = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
			return [...document.querySelectorAll('#auction-grid .ra-panel')]
				.filter(vis)
				.map((p) => p.getBoundingClientRect().height);
		});
		if (heights.length > 1 && Math.max(...heights) - Math.min(...heights) > 2) {
			throw new Error(`auction card heights differ: ${heights.map((h) => Math.round(h))}`);
		}

		// The footer must not link to routes that do not exist.
		const deadLinks = await page.evaluate(() =>
			[...document.querySelectorAll('footer a')]
				.map((a) => a.getAttribute('href'))
				.filter((href) => href?.startsWith('/') && !['/market/', '/'].includes(href))
		);
		if (deadLinks.length) throw new Error(`dead footer links: ${deadLinks}`);
	},
	trade: async (page) => {
		const facts = await page.evaluate(() => {
			const vis = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
			const select = [...document.querySelectorAll('button')].filter(
				(b) => b.textContent.trim() === 'Select' && !b.disabled
			);
			return {
				cards: [...document.querySelectorAll('.ra-card')].filter(vis).length,
				sections: [...document.querySelectorAll('h2')].map((h) => h.textContent.trim()),
				selects: select.length
			};
		});
		if (facts.cards < 10) throw new Error(`expected trade cards, got ${facts.cards}`);
		for (const section of ['My Cards (12)', 'Their Cards (12)']) {
			if (!facts.sections.includes(section)) throw new Error(`missing section ${section}`);
		}
		if (facts.selects < 10) throw new Error(`expected Select buttons, got ${facts.selects}`);

		// Selecting a card moves it into My Offer and reveals the submit button.
		await page.evaluate(() => {
			const button = [...document.querySelectorAll('button')].filter(
				(b) => b.textContent.trim() === 'Select' && !b.disabled
			)[0];
			button?.click();
		});
		await page.waitForTimeout(300);
		const offer = await page.evaluate(() => {
			const text = document.body.innerText.toLowerCase();
			return {
				offer: text.includes('my offer (1)'),
				submit: text.includes('propose trade to yang fan')
			};
		});
		if (!offer.offer) throw new Error('card did not move into My Offer');
		if (!offer.submit) throw new Error('submit trade button missing');

		// Dense card grid (3+ tracks on desktop) with a tall inner scroll.
		const grid = await page.evaluate(() => {
			const container = document.querySelector('.trade-grid-container');
			const layout = document.querySelector('.grid-layout');
			const columns = layout ? getComputedStyle(layout).gridTemplateColumns.split(' ').length : 0;
			return {
				columns,
				width: window.innerWidth,
				maxHeight: container ? parseFloat(getComputedStyle(container).maxHeight) : 0
			};
		});
		if (grid.width >= 768 && grid.columns < 3) {
			throw new Error(`trade grid too sparse: ${grid.columns} columns`);
		}
		if (grid.maxHeight < 500) throw new Error(`trade grid too short: ${grid.maxHeight}px`);
	},
	stats: async (page) => {
		// The 24 pulls of the snapshot, then the older page once the end is near.
		await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
		await page.getByText('No older pulls.').waitFor({ timeout: 5000 });
		await page.evaluate(() => {
			for (const img of document.querySelectorAll('.ra-card img')) img.loading = 'eager';
			window.scrollTo(0, 0);
		});
		await page.waitForFunction(() =>
			[...document.querySelectorAll('.ra-card img')].every((img) => img.complete)
		);
		// innerText reflects text-transform, so compare lowercased.
		const facts = await page.evaluate(() => {
			const vis = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
			const text = document.body.innerText.toLowerCase();
			return {
				cards: [...document.querySelectorAll('.ra-card')].filter(vis).length,
				cardArt: [...document.querySelectorAll('.ra-card img')]
					.filter((img) => vis(img))
					.every((img) => img.complete && img.naturalWidth > 0),
				facts: ['best iv today', 'last collector', 'pulled this week'].every((f) =>
					text.includes(f)
				),
				tiers: ['common', 'uncommon', 'rare', 'very rare', 'legendary', 'collector'].every((tier) =>
					text.includes(tier)
				),
				today: text.replace(/[\s,]/g, '').includes('1284')
			};
		});
		if (facts.cards !== 36) throw new Error(`expected 24 + 12 pulls, got ${facts.cards}`);
		if (!facts.cardArt) throw new Error('a pull is missing its art');
		if (!facts.facts) throw new Error('the three facts are missing');
		if (!facts.tiers) throw new Error('not all six tiers are listed');
		if (!facts.today) throw new Error('cards pulled today count missing');
		// Horizontal overflow is checked by the shared audit below.
	},
	'admin-manage': async (page) => {
		const picks = await page.evaluate(
			() => document.querySelectorAll('a[href^="?player="]').length
		);
		if (picks < 3) throw new Error(`expected 3 players to pick, got ${picks}`);
	},
	'admin-everyone': async (page) => {
		await page.getByRole('button', { name: 'Give to 4,213 players' }).waitFor({ timeout: 5000 });
	},
	'admin-manage-player': async (page) => {
		await page.getByLabel('Amount').fill('500');
		await page.getByRole('button', { name: 'Give 500 liens to BlakeBell' }).waitFor();
	},
	'admin-overview': async (page) => {
		const text = (await page.evaluate(() => document.body.innerText)).toLowerCase();
		const charts = await page.evaluate(() => document.querySelectorAll('canvas').length);
		if (!text.includes('active today')) throw new Error('overview tiles missing');
		if (charts < 4) throw new Error(`expected 4 charts, got ${charts}`);
	},
	'admin-economy': async (page) => {
		const text = (await page.evaluate(() => document.body.innerText)).toLowerCase();
		const charts = await page.evaluate(() => document.querySelectorAll('canvas').length);
		if (!text.includes('balance percentiles')) throw new Error('economy sections missing');
		if (charts < 4) throw new Error(`expected 4 charts, got ${charts}`);
		if (!text.includes('30d')) throw new Error('range buttons missing');
	},
	'admin-alts': async (page) => {
		const facts = await page.evaluate(() => {
			const links = [...document.querySelectorAll('a')].map((a) => a.getAttribute('href') ?? '');
			return {
				rows: [...document.querySelectorAll('tbody tr')].length,
				pairEvents: links.some((h) =>
					h.includes('/events/?player=220000000000000101&other=220000000000000001')
				),
				playerLinks: links.filter((h) => h.startsWith('/admin/monitoring/players/?id=')).length
			};
		});
		if (facts.rows < 2) throw new Error(`expected 2 alt pairs, got ${facts.rows}`);
		if (!facts.pairEvents) throw new Error('pair does not link to filtered events');
		if (facts.playerLinks < 4) throw new Error('pairs do not link to the players');
	},
	'admin-players': async (page) => {
		const facts = await page.evaluate(() => ({
			search: !!document.querySelector('input[type="search"]'),
			rows: [...document.querySelectorAll('tbody tr')].length,
			drill: [...document.querySelectorAll('a')].some((a) =>
				(a.getAttribute('href') ?? '').startsWith('/admin/monitoring/players/?id=')
			)
		}));
		if (!facts.search) throw new Error('player search missing');
		if (facts.rows < 3) throw new Error(`expected 3 players, got ${facts.rows}`);
		if (!facts.drill) throw new Error('players do not link to the drill-down');
	},
	'admin-player': async (page) => {
		const text = (await page.evaluate(() => document.body.innerText)).toLowerCase();
		if (!text.includes('blakebell')) throw new Error('drill-down shows no username');
		if (!text.includes('ledger')) throw new Error('drill-down shows no ledger tile');
		if (!text.includes('counterparties')) throw new Error('drill-down shows no counterparties');
	},
	'admin-activity': async (page) => {
		const text = (await page.evaluate(() => document.body.innerText)).toLowerCase();
		const charts = await page.evaluate(() => document.querySelectorAll('canvas').length);
		for (const mode of ['dungeon', 'duel', 'arena', 'pve']) {
			if (!text.includes(mode)) throw new Error(`game mode tile missing: ${mode}`);
		}
		if (charts < 3) throw new Error(`expected 3 charts, got ${charts}`);
	},
	'admin-cards': async (page) => {
		const text = (await page.evaluate(() => document.body.innerText)).toLowerCase();
		const charts = await page.evaluate(() => document.querySelectorAll('canvas').length);
		if (!text.includes('upgrade spend')) throw new Error('upgrade tiles missing');
		if (charts < 2) throw new Error(`expected 2 charts, got ${charts}`);
	},
	'admin-market': async (page) => {
		const text = (await page.evaluate(() => document.body.innerText)).toLowerCase();
		if (!text.includes('median prices')) throw new Error('median prices section missing');
		if (!text.includes('open listings')) throw new Error('open market tiles missing');
	},
	'admin-health': async (page) => {
		const text = (await page.evaluate(() => document.body.innerText)).toLowerCase();
		if (!text.includes('reconciliation')) throw new Error('reconciliation section missing');
		if (!text.includes('monitoring:rollup')) throw new Error('failed job missing');
		if (!text.includes('retryable')) throw new Error('job state tiles missing');
	},
	'admin-events': async (page) => {
		const raw = await page.evaluate(() => document.body.innerText);
		const text = raw.toLowerCase();
		const rows = await page.evaluate(() => [...document.querySelectorAll('tbody tr')].length);
		if (rows === 0) throw new Error('no event rows');
		if (!text.includes('apply')) throw new Error('filter form missing');
		// Ⱡ is a real uppercase letter — its toLowerCase is another glyph —
		// so the money description is matched against the raw text.
		if (!raw.includes('+500 Ⱡ · daily')) throw new Error('event description missing');
	},
	'admin-forbidden': async (page) => {
		const text = await page.evaluate(() => document.body.innerText);
		if (!text.includes("You're not allowed here.")) {
			throw new Error(`forbidden state not shown: ${text.slice(0, 120)}`);
		}
	}
};

// ---------------------------------------------------------------------------
if (!existsSync(BUILD) || !existsSync(path.join(BUILD, 'index.html'))) {
	console.error('www/build is missing — run `npm run build -w www` first.');
	process.exit(1);
}

const { chromium } = await loadPlaywright();
const { server, port } = await serveStatic(BUILD);
const base = `http://127.0.0.1:${port}`;

mkdirSync(SHOTS, { recursive: true });
for (const file of readdirSync(SHOTS)) rmSync(path.join(SHOTS, file));

const browser = await chromium.launch({ headless: true });

const INK = [
	'rgb(242, 236, 250)', // --ra-ink-hi
	'rgb(207, 195, 224)', // --ra-ink
	'rgb(156, 143, 181)', // --ra-ink-lo
	'rgb(110, 98, 136)' // --ra-ink-faint
];
const ACCENTS = [
	'rgb(242, 169, 59)', // --ra-torch
	'rgb(255, 197, 92)', // --ra-torch-bright
	'rgb(227, 55, 74)', // --ra-danger / team red
	'rgb(124, 252, 0)', // --ra-success
	'rgb(18, 10, 28)', // --ra-canvas-0 (text on torch buttons)
	'rgb(180, 180, 191)', // --ra-rarity-common-bright (IV tints)
	'rgb(168, 255, 87)', // --ra-rarity-uncommon-bright
	'rgb(180, 227, 247)', // --ra-rarity-rare-bright
	'rgb(209, 139, 232)', // --ra-rarity-very-rare-bright
	'rgb(255, 229, 102)', // --ra-rarity-legendary-bright
	'rgb(255, 102, 102)' // --ra-rarity-collector-bright
];
const CANVAS0 = 'rgb(18, 10, 28)';

let failed = 0;
for (const viewport of VIEWPORTS) {
	const context = await browser.newContext({
		viewport: { width: viewport.width, height: viewport.height },
		deviceScaleFactor: viewport.deviceScaleFactor
	});

	const problems = [];
	page_loop: for (const shot of PAGES) {
		const page = await context.newPage();
		page.on('console', (msg) => {
			if (msg.type() === 'error' && !msg.text().includes('SSE connection error')) {
				problems.push(`console: ${msg.text().slice(0, 160)}`);
			}
		});
		page.on('pageerror', (err) => problems.push(`pageerror: ${String(err).slice(0, 160)}`));
		page.on('response', (res) => {
			const url = res.url();
			if (res.status() >= 400 && !url.includes('/apis/') && !url.includes('/dungeons/static/')) {
				problems.push(`http ${res.status()}: ${new URL(url).pathname}`);
			}
		});

		await page.route('**/apis/**', (route) => routeApi(route, route.request().url()));
		await page.route('**/cdn/**', (route) => routeCdn(route, route.request().url()));
		await page.route('**/dungeons/static/*', (route) =>
			route.fulfill({
				status: 200,
				contentType: 'text/javascript',
				body: '/* the game is served by the bot at runtime */'
			})
		);

		try {
			adminForbidden = shot.forbidden === true;
			await page.goto(base + shot.url, { waitUntil: 'load' });
			await page.evaluate(() => document.fonts.ready);
			// Let mount fetches and GSAP sequences settle.
			await page.waitForTimeout(2500);
			const file = path.join(SHOTS, `${shot.name}-${viewport.name}.png`);
			await page.screenshot({ path: file, fullPage: true });
			console.log(
				`[shots] ${shot.name} @ ${viewport.name} -> ${path.relative(process.cwd(), file)}`
			);

			// Automated look pass: overflow, broken art, fonts and text colors.
			// Expected colors cross the boundary as arrays; Sets would not.
			const audit = await page.evaluate(
				([canvas0, ink, accents]) => {
					const doc = document.documentElement;
					// Hidden responsive duplicates never fetch their lazy images.
					const visible = (el) =>
						!!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
					const nearViewport = (el) => el.getBoundingClientRect().top < window.innerHeight * 2;
					const broken = [...document.images]
						.filter(
							(img) =>
								visible(img) && nearViewport(img) && (!img.complete || img.naturalWidth === 0)
						)
						.map((img) => new URL(img.src).pathname);
					const root = document.querySelector('main, .ra-backdrop');
					const heading = document.querySelector('h1, h2');
					const firstFamily = (value) => value.split(',')[0].replace(/["']/g, '');
					const headingFont = heading ? firstFamily(getComputedStyle(heading).fontFamily) : null;
					const bodyFont = firstFamily(getComputedStyle(root ?? document.body).fontFamily);
					const colors = new Set();
					for (const el of document.querySelectorAll('h1, h2, h3, p, a, span, button')) {
						const style = getComputedStyle(el);
						if (Number(style.opacity) === 0) continue;
						colors.add(style.color);
					}
					const offPalette = [...colors].filter(
						(c) =>
							!ink.includes(c) && !accents.includes(c) && c !== canvas0 && !c.startsWith('rgba')
					);
					// GSAP leaves from-states behind when it defers a tween whose
					// target has a CSS transition: interactive elements must be visible.
					const invisible = [...document.querySelectorAll('a, button:not(:disabled), h1')]
						.filter((el) => Number(getComputedStyle(el).opacity) < 0.5)
						.map(
							(el) => el.tagName.toLowerCase() + ':' + (el.textContent ?? '').trim().slice(0, 24)
						);
					return {
						overflowX: doc.scrollWidth - doc.clientWidth,
						broken,
						backdrop: root ? getComputedStyle(root).backgroundColor : null,
						headingFont,
						bodyFont,
						offPalette,
						invisible
					};
				},
				[CANVAS0, INK, ACCENTS]
			);

			if (audit.overflowX > 0) problems.push(`horizontal overflow: ${audit.overflowX}px`);
			if (audit.broken.length) problems.push(`broken images: ${audit.broken.join(', ')}`);
			if (!shot.migrated) continue page_loop; // style checks scope to the migrated pages
			if (audit.backdrop !== CANVAS0) {
				problems.push(`backdrop not canvas-0: ${audit.backdrop}`);
			}
			if (audit.headingFont && audit.headingFont !== 'Chakra Petch') {
				problems.push(`heading font: ${audit.headingFont}`);
			}
			if (audit.bodyFont && audit.bodyFont !== 'Sora') {
				problems.push(`body font: ${audit.bodyFont}`);
			}
			if (audit.offPalette.length) {
				problems.push(`off-palette text: ${[...new Set(audit.offPalette)].join(', ')}`);
			}
			if (audit.invisible.length) {
				problems.push(`invisible elements: ${[...new Set(audit.invisible)].join(', ')}`);
			}

			if (EXPECTATIONS[shot.name]) {
				try {
					await EXPECTATIONS[shot.name](page);
				} catch (err) {
					problems.push(`${shot.name}: ${err.message}`);
				}
			}
		} catch (err) {
			failed += 1;
			console.error(
				`[shots] FAILED ${shot.name} @ ${viewport.name}: ${err.message.split('\n')[0]}`
			);
		} finally {
			adminForbidden = false;
			await page.close();
		}
	}

	await context.close();

	if (problems.length) {
		console.warn(`[shots] audit @ ${viewport.name}:`);
		for (const problem of new Set(problems)) console.warn(`  - ${problem}`);
	}
}

await browser.close();
server.close();
process.exit(failed ? 1 : 0);

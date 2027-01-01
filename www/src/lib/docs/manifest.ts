export type DocGroup = 'Start' | 'Activities' | 'Economy' | 'Reference';
export type DevDocGroup = 'Start here' | 'Systems' | 'Workflow';

export interface DocPage<G extends string = DocGroup> {
	slug: string;
	title: string;
	group: G;
	blurb: string;
}

export const DOC_GROUPS: DocGroup[] = ['Start', 'Activities', 'Economy', 'Reference'];

// One entry per page under src/content/docs. The sidebar, the index grid and
// the prev and next links all read this list, so the order here is the order
// readers walk through the guide.
export const DOC_PAGES: DocPage[] = [
	{
		slug: 'start',
		title: 'Getting started',
		group: 'Start',
		blurb: 'Add the bot, open your first box and learn the daily commands.'
	},
	{
		slug: 'cards',
		title: 'Cards and rarity',
		group: 'Start',
		blurb: 'Tiers from Common to Collector, and what IV, EV and levels do.'
	},
	{
		slug: 'dungeons',
		title: 'Dungeons',
		group: 'Activities',
		blurb: 'A run of rooms with your selected card: loot, a boss, a knockout risk.'
	},
	{
		slug: 'duels',
		title: 'Duels',
		group: 'Activities',
		blurb: 'Challenge another player to a card fight.'
	},
	{
		slug: 'arena',
		title: 'Arena',
		group: 'Activities',
		blurb: 'A server-wide raid: one boss, one shared health pool, everyone joins.'
	},
	{
		slug: 'hunts',
		title: 'Community hunts',
		group: 'Activities',
		blurb: 'Vote for new teams, then win arenas in every server to release them.'
	},
	{
		slug: 'grimm',
		title: 'Grimm',
		group: 'Activities',
		blurb: 'Solo, turn-based Grimm hunts with your selected card.'
	},
	{
		slug: 'forge',
		title: 'The forge',
		group: 'Activities',
		blurb: 'Gamble liens for EV, and spend Dust on guaranteed buffs.'
	},
	{
		slug: 'trades',
		title: 'Trading',
		group: 'Economy',
		blurb: 'Send card offers and counters to other players.'
	},
	{
		slug: 'market',
		title: 'Market',
		group: 'Economy',
		blurb: 'RWBYzon listings, live auctions and the shop.'
	},
	{
		slug: 'commands',
		title: 'Commands',
		group: 'Reference',
		blurb: 'Every slash command the bot takes, grouped the way /help groups them.'
	}
];

export const DEV_DOC_GROUPS: DevDocGroup[] = ['Start here', 'Systems', 'Workflow'];

// The developer docs, served under /docs/developer/. Same rules as the guide:
// one entry per page under src/content/docs/developer, in reading order.
export const DEV_DOC_PAGES: DocPage<DevDocGroup>[] = [
	{
		slug: 'overview',
		title: 'Architecture',
		group: 'Start here',
		blurb: 'One Go binary, three modules, Postgres for everything. How a click travels.'
	},
	{
		slug: 'setup',
		title: 'Local setup',
		group: 'Start here',
		blurb: 'Run the bot, the web app and the tests on your machine.'
	},
	{
		slug: 'duels',
		title: 'Duels and the fight engine',
		group: 'Systems',
		blurb: 'The deterministic fight simulator, card scripts, and the duel service around it.'
	},
	{
		slug: 'frontend',
		title: 'Web app and design system',
		group: 'Systems',
		blurb: 'SvelteKit, the Activity, design tokens and the preview routes.'
	},
	{
		slug: 'workflow',
		title: 'Changes and releases',
		group: 'Workflow',
		blurb: 'Branches, checks, rulebooks, migrations, patch notes and shipping to prod.'
	}
];

export function docHref(slug: string): string {
	return `/docs/${slug}/`;
}

export function devDocHref(slug: string): string {
	return `/docs/developer/${slug}/`;
}

function neighbors<P extends { slug: string }>(pages: P[], slug: string): { prev?: P; next?: P } {
	const i = pages.findIndex((p) => p.slug === slug);
	return {
		prev: i > 0 ? pages[i - 1] : undefined,
		next: i >= 0 && i < pages.length - 1 ? pages[i + 1] : undefined
	};
}

export function docNeighbors(slug: string): { prev?: DocPage; next?: DocPage } {
	return neighbors(DOC_PAGES, slug);
}

export function devDocNeighbors(slug: string): {
	prev?: DocPage<DevDocGroup>;
	next?: DocPage<DevDocGroup>;
} {
	return neighbors(DEV_DOC_PAGES, slug);
}

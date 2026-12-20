export type DocGroup = 'Start' | 'Activities' | 'Economy' | 'Reference';

export interface DocPage {
	slug: string;
	title: string;
	group: DocGroup;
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

export function docHref(slug: string): string {
	return `/docs/${slug}/`;
}

export function docNeighbors(slug: string): { prev?: DocPage; next?: DocPage } {
	const i = DOC_PAGES.findIndex((p) => p.slug === slug);
	return {
		prev: i > 0 ? DOC_PAGES[i - 1] : undefined,
		next: i >= 0 && i < DOC_PAGES.length - 1 ? DOC_PAGES[i + 1] : undefined
	};
}

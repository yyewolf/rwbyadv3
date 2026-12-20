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
		blurb: 'Add the bot, pull your first card and learn the few commands everything else hangs off.'
	},
	{
		slug: 'cards',
		title: 'Cards and rarity',
		group: 'Start',
		blurb: 'The tier ladder from Common to Collector, and what IV and EV do to a card.'
	},
	{
		slug: 'dungeons',
		title: 'Dungeons',
		group: 'Activities',
		blurb: 'Dive into a floor, fight what lives there and bring the loot home.'
	},
	{
		slug: 'duels',
		title: 'Duels',
		group: 'Activities',
		blurb: 'Challenge another player and clash card against card.'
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
		blurb: 'Offer a swap, haggle over counters and complete the trade.'
	},
	{
		slug: 'market',
		title: 'Market',
		group: 'Economy',
		blurb: 'RWBYzon listings and live auctions, in Discord and on the web.'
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

// The Activity's Home APIs: the collection, the shop, the missions and
// starting a dungeon run. Success answers plain JSON; errors come in the
// envelope, and the helpers surface the server's sentence for the screen to
// show as it is.
import { get, post, put } from '../request';
import { quiet, settle } from '../result';

const BASE = '/apis/activity';

export type Stats = {
	health: number;
	aura: number;
	armor: number;
	damage: number;
	healing: number;
	speed: number;
};

/** A card of the backpack. number is the one /info and /select answer to. */
export type OwnedCard = {
	id: string;
	number: number;
	cardType: string;
	name: string;
	rarity: number;
	level: number;
	xp: number;
	xpNext: number;
	iv: number;
	ev: number;
	buffs: number;
	grimm: boolean;
	favorite: boolean;
	categories: string[];
	stats: Stats;
};

export type Collection = { selectedId: string; cards: OwnedCard[] };

export const getCards = () => settle(get<Collection>(`${BASE}/cards`, quiet));

export const selectCard = (card: string) =>
	settle(put<Collection>(`${BASE}/cards/selected`, { card }, quiet));

/** Hides the getting started list on Home for good, on every device. */
export const hideFirstSteps = () =>
	settle(post<{ hidden: boolean }>(`${BASE}/first-steps/hide`, {}, quiet));

export const setFavorite = (card: string, favorite: boolean) =>
	settle(put<{ favorite: boolean }>(`${BASE}/cards/favorite`, { card, favorite }, quiet));

export type ShopItem = {
	id: string;
	name: string;
	price: number;
	currency: 'liens' | 'dust' | 'none';
};

export type Shop = {
	liens: number;
	dust: number;
	boostUntil: number | null;
	boxes: number;
	maxAmount: number;
	items: ShopItem[];
	cards: { id: string; name: string }[];
};

export const getShop = () => settle(get<Shop>(`${BASE}/shop`, quiet));

export const buy = (item: string, amount: number, card = '') =>
	settle(post<{ message: string; shop: Shop }>(`${BASE}/shop/buy`, { item, amount, card }, quiet));

export type Expedition = {
	kind: string;
	title: string;
	card: OwnedCard;
	endsAt: number;
};

export type ExpeditionKind = {
	kind: 'mission' | 'hunt';
	label: string;
	takes: 'characters' | 'grimm';
	seconds: number;
	busy: boolean;
};

export type Missions = { expeditions: Expedition[]; kinds: ExpeditionKind[] };

export const getMissions = () => settle(get<Missions>(`${BASE}/missions`, quiet));

export const startMission = (kind: string, card: string) =>
	settle(post<{ message: string; missions: Missions }>(`${BASE}/missions`, { kind, card }, quiet));

/** Starts the player's dungeon run in this instance, or resumes the one going. */
export const enterDungeon = (instance: string, channel: string | null) =>
	settle(
		post<{ id: string; resumed: boolean }>(
			`${BASE}/dungeon?${new URLSearchParams({ instance })}`,
			{ channel: channel ?? '' },
			quiet
		)
	);

/** Starts the player's solo Grimm fight in this instance, or resumes the one
 * going. A fight belongs to no guild, so the instance is only checked. */
export const startGrimm = (instance: string) =>
	settle(
		post<{ id: string; resumed: boolean }>(
			`${BASE}/grimm?${new URLSearchParams({ instance })}`,
			{},
			quiet
		)
	);

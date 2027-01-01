import { get, post } from '../request';
import type { Response } from '../types';
import { EVENT_KINDS } from './events.js';

/** One entry of a list the panel offers. */
export type Choice = { id: string; name: string };

/** GET /apis/admin/options: everything an action can name, and its limits. */
export type GrantOptions = {
	cards: (Choice & { grimm: boolean })[];
	sets: string[];
	badges: Choice[];
	packSets: string[];
	maxAmount: number;
	maxBoxes: number;
	maxLevel: number;
	maxEv: number;
	maxBuffs: number;
	maxBackpack: number;
	maxBoostHours: number;
	maxSuspendDays: number;
	maxGiftAmount: number;
	maxGiftBoxes: number;
	maxNote: number;
};

export type BoxType = 'classic' | 'rare' | 'special';

/** Boxes of one kind; card or set, never both, ties special boxes. */
export type Boxes = { type: BoxType; amount: number; card?: string; set?: string };

/** The values a card's stats are computed from; ev in points. */
export type CardValues = { level: number; rarity: number; iv: number; ev: number; buffs: number };

/** The kind of a box, without how many. */
export type BoxKind = Omit<Boxes, 'amount'>;

/** One thing to give, tagged with the endpoint that gives it. */
export type Grant =
	| { what: 'liens' | 'dust' | 'xp'; amount: number }
	| ({ what: 'boxes' } & Boxes)
	| ({ what: 'cards'; type: string } & CardValues)
	| { what: 'badges'; badge: string }
	| { what: 'veteran-pack'; set?: string; again?: boolean };

/** The DM that tells the player about a gift, with the admin's words in it. */
export type Notice = { tell: true; note: string };

/** One thing to take back. */
export type Take =
	| { what: 'liens' | 'dust'; amount: number }
	| ({ what: 'boxes' } & Boxes)
	| { what: 'badges'; badge: string };

/** GET players/{id}/cards: one card as the editor starts from it. */
export type PlayerCard = CardValues & {
	id: string;
	type: string;
	name: string;
	grimm: boolean;
	xp: number;
	xpThreshold: number;
	available: boolean;
};

/** GET card-stats: what a card fights with. */
export type CardStats = {
	health: number;
	aura: number;
	armor: number;
	damage: number;
	healing: number;
	speed: number;
};

/** The ledger kinds that record an admin's action, as the events filter takes them. */
export const ADMIN_KINDS = EVENT_KINDS.filter((k) => k.startsWith('admin.')).join(',');

/**
 * Typed text as a whole number, or null when it is not one from min to max.
 * Spaces and thousands separators are allowed, so a pasted "10,000" reads as
 * ten thousand; decimals never do.
 */
export function parseWhole(text: string, min: number, max: number): number | null {
	const t = text.trim();
	if (!/^(\d+|\d{1,3}([, ]\d{3})+)$/.test(t)) return null;
	const n = Number(t.replace(/[, ]/g, ''));
	return n >= min && n <= max ? n : null;
}

/** Typed text as a number with a decimal point, or null outside 0 to max. */
export function parseDecimal(text: string, max: number): number | null {
	const t = text.trim();
	if (!/^\d+(\.\d+)?$/.test(t)) return null;
	const n = Number(t);
	return n <= max ? n : null;
}

/** A card's values as the form holds them. */
export type CardText = Record<keyof CardValues, string>;

/** The form of a fresh card. */
export const NEW_CARD: CardText = { level: '1', rarity: '0', iv: '50', ev: '0', buffs: '0' };

/** A card's values as text. IVs are rolled with many decimals; two are shown. */
export function cardText(card: CardValues): CardText {
	return {
		level: String(card.level),
		rarity: String(card.rarity),
		iv: String(Math.round(card.iv * 100) / 100),
		ev: String(card.ev),
		buffs: String(card.buffs)
	};
}

/** Each typed value read back, null where it is out of bounds. */
export function parseCard(
	text: CardText,
	options: GrantOptions
): Record<keyof CardValues, number | null> {
	return {
		level: parseWhole(text.level, 1, options.maxLevel),
		rarity: parseWhole(text.rarity, 0, 5),
		iv: parseDecimal(text.iv, 100),
		ev: parseDecimal(text.ev, options.maxEv),
		buffs: parseWhole(text.buffs, 0, options.maxBuffs)
	};
}

/** The whole card, or null while a value is wrong. */
export function cardValues(text: CardText, options: GrantOptions): CardValues | null {
	const parsed = parseCard(text, options);
	return Object.values(parsed).includes(null) ? null : (parsed as CardValues);
}

/**
 * What an edit changes: only the fields whose text the admin touched, so the
 * decimals the form does not show are never rounded away. Null while a
 * touched field is wrong.
 */
export function cardChanges(
	card: PlayerCard,
	text: CardText,
	xp: string,
	options: GrantOptions
): Partial<CardValues & { xp: number }> | null {
	const before = cardText(card);
	const parsed = parseCard(text, options);
	const changes: Partial<CardValues & { xp: number }> = {};
	for (const key of Object.keys(before) as (keyof CardValues)[]) {
		if (text[key].trim() === before[key]) continue;
		const value = parsed[key];
		if (value === null) return null;
		changes[key] = value;
	}
	if (xp.trim() !== String(card.xp)) {
		const value = parseWhole(xp, 0, Number.MAX_SAFE_INTEGER);
		if (value === null) return null;
		changes.xp = value;
	}
	return changes;
}

const count = new Intl.NumberFormat('en-US');

function nameOf(list: Choice[], id: string): string {
	return list.find((c) => c.id === id)?.name ?? id;
}

/** What a kind of box is tied to, in words; "" for a plain one. */
export function boxTie(box: { card?: string; set?: string }, options: GrantOptions): string {
	return box.card ? nameOf(options.cards, box.card) : (box.set ?? '');
}

/** The thing in words, for the button that gives or takes it: "500 liens". */
export function describe(thing: Grant | Take, options: GrantOptions): string {
	switch (thing.what) {
		case 'liens':
			return `${count.format(thing.amount)} liens`;
		case 'dust':
			return `${count.format(thing.amount)} dust`;
		case 'xp':
			return `${count.format(thing.amount)} XP`;
		case 'badges':
			return `${nameOf(options.badges, thing.badge)} badge`;
		case 'cards':
			return `${nameOf(options.cards, thing.type)} (level ${thing.level})`;
		case 'veteran-pack':
			return 'the veteran pack';
		case 'boxes': {
			const boxes = `${count.format(thing.amount)} ${thing.type} ${thing.amount === 1 ? 'box' : 'boxes'}`;
			const tie = boxTie(thing, options);
			return tie ? `${boxes} (${tie})` : boxes;
		}
	}
}

const quiet = { notifyOnError: false };
const player = (id: string) => `/apis/admin/players/${encodeURIComponent(id)}`;

/** What an action says it did. */
export type Done = Response<{ message: string }>;

/** What can be given. */
export function getGrantOptions(): Promise<Response<GrantOptions>> {
	return get<GrantOptions>('/apis/admin/options', quiet);
}

/** Gives one thing. Like every action, the form shows its errors. */
export function giveGrant(
	playerId: string,
	grant: Grant,
	reason: string,
	notice?: Notice
): Promise<Done> {
	const { what, ...body } = grant;
	return post(`${player(playerId)}/${what}`, { ...body, reason, ...notice }, quiet);
}

/** Takes one thing back. */
export function takeBack(playerId: string, take: Take, reason: string): Promise<Done> {
	const { what, ...body } = take;
	return post(`${player(playerId)}/take/${what}`, { ...body, reason }, quiet);
}

/** The player's unopened boxes, counted by kind. */
export function getShelf(playerId: string): Promise<Response<Boxes[]>> {
	return get<Boxes[]>(`${player(playerId)}/boxes`, quiet);
}

/** Every card of the player, in inventory order. */
export function getPlayerCards(playerId: string): Promise<Response<PlayerCard[]>> {
	return get<PlayerCard[]>(`${player(playerId)}/cards`, quiet);
}

/** Changes a card. */
export function editCard(
	playerId: string,
	cardId: string,
	changes: Partial<CardValues & { xp: number }>,
	reason: string
): Promise<Done> {
	return post(`${player(playerId)}/cards/${cardId}`, { ...changes, reason }, quiet);
}

/** Deletes a card. */
export function removeCard(playerId: string, cardId: string, reason: string): Promise<Done> {
	return post(`${player(playerId)}/cards/${cardId}/remove`, { reason }, quiet);
}

/** What a card with these values would fight with. */
export function getCardStats(type: string, values: CardValues): Promise<Response<CardStats>> {
	const query = new URLSearchParams({ type });
	for (const [k, v] of Object.entries(values)) query.set(k, String(v));
	return get<CardStats>(`/apis/admin/card-stats?${query}`, quiet);
}

/** A card on the market; price is an auction's highest bid, 0 without one. */
export type Sale = {
	id: string;
	name: string;
	grimm: boolean;
	rarity: number;
	level: number;
	price: number;
	endsAt: string | null;
};

/** GET players/{id}/account: limits, suspension and sales. */
export type Account = {
	backpackLevel: number;
	xpBoostUntil: string | null;
	dungeonsLeft: number;
	maxDungeons: number;
	today: { duels: number; grimm: number; arenas: number; chat: number; drops: number };
	suspended: boolean;
	/** Null for a suspension without an end. */
	suspendedUntil: string | null;
	listings: Sale[];
	auctions: Sale[];
};

/** The account of a player. */
export function getAccount(playerId: string): Promise<Response<Account>> {
	return get<Account>(`${player(playerId)}/account`, quiet);
}

/** One change to an account, tagged with the endpoint that makes it. */
export type Fix =
	| { what: 'limits/reset' | 'dungeons/refill' | 'unsuspend' }
	| { what: 'backpack'; level: number }
	| { what: 'boost'; hours: number }
	| { what: 'suspend'; days: number };

/** Changes an account. */
export function fixAccount(playerId: string, fix: Fix, reason: string): Promise<Done> {
	const { what, ...body } = fix;
	return post(`${player(playerId)}/${what}`, { ...body, reason }, quiet);
}

/** Calls a sale off; the player gets the card back. */
export function cancelSale(
	playerId: string,
	kind: 'listings' | 'auctions',
	id: string,
	reason: string
): Promise<Done> {
	return post(`${player(playerId)}/${kind}/${id}/cancel`, { reason }, quiet);
}

/** What everyone can be given at once. */
export type Gift = { what: 'liens' | 'dust'; amount: number } | ({ what: 'boxes' } & Boxes);

/** How many players a gift reaches, and the id that makes sending it twice harmless. */
export type Recipients = { id: string; players: number };

/** Counts who played in the last days; 0 is everyone. */
export function getRecipients(activeDays: number): Promise<Response<Recipients>> {
	return get<Recipients>(`/apis/admin/everyone?activeDays=${activeDays}`, quiet);
}

/** Gives the same thing to every player. */
export function giveEveryone(
	id: string,
	activeDays: number,
	gift: Gift,
	reason: string
): Promise<Done> {
	return post('/apis/admin/everyone', { id, activeDays, ...gift, reason }, quiet);
}

// The Forge's API: the upgrade state of one card and the calls that start a
// session over it and push or bank it, like the Shop and Missions call the
// Activity's own endpoints. Success answers plain JSON; errors come in the
// envelope with the sentence the screen shows as it is.
import { get, post } from '../request';
import type { Response } from '../types';
import type { OwnedCard, Stats } from '../activity/api';

export type { Stats } from '../activity/api';

const BASE = '/apis/activity/upgrade';
const quiet = { notifyOnError: false };

export type Result<T> = { ok: true; data: T } | { ok: false; error: string };

async function run<T>(p: Promise<Response<T>>): Promise<Result<T>> {
	const res = await p;
	if (res.meta?.success === false || res.error != null) {
		return { ok: false, error: res.error?.message || 'Something went wrong. Try again.' };
	}
	if (res.data != null) return { ok: true, data: res.data };
	return { ok: true, data: res as unknown as T };
}

/** The player's open session, on any card, as the Forge shows it. */
export type ForgeSession = {
	id: string;
	cardId: string;
	cardName: string;
	startEv: number;
	unbanked: number;
	pushes: number;
	nextOdds: number;
	fee: number;
	/** When an idle session auto-banks, in RFC 3339. */
	expiresAt: string;
};

export type ForgeState = {
	card: OwnedCard;
	/** The centi-EV this state was built at: start echoes it back, so the fee
	 * is pinned to the price shown. */
	evCenti: number;
	cap: number;
	fee: number;
	firstOdds: number;
	liens: number;
	/** Why Start is impossible, or null when it is not. */
	refusal: string | null;
	/** Where the card's Dust buffs stand: the count and the cap, the price
	 * of the next one in Dust (null at the cap, where none exists) with
	 * the stats one more buff would give (null there too), and the
	 * player's Dust balance. */
	buffs: number;
	maxBuffs: number;
	buffCost: number | null;
	dust: number;
	statsBuffed: Stats | null;
	statsNow: Stats;
	statsBanked: Stats | null;
	session: ForgeSession | null;
};

/** What one push did. */
export type PushStep = 'hit' | 'miss' | 'capped' | 'expired';

export type PushResult = {
	step: PushStep;
	gained: number;
	big: boolean;
	lost: number;
	banked: number;
	state: ForgeState;
};

export type BankResult = { banked: number; state: ForgeState };

export const getForgeState = (cardId: string) => run(get<ForgeState>(`${BASE}/${cardId}`, quiet));

export const startForge = (cardId: string, evCenti: number) =>
	run(post<ForgeState>(`${BASE}/${cardId}/start`, { evCenti }, quiet));

/** Buys the card's next Dust buff, as the screen confirmed it: a card that
 * moved since refuses with the buff rules' sentence. */
export const buff = (cardId: string, expectedBuffs: number) =>
	run(post<ForgeState>(`${BASE}/${cardId}/buff`, { expectedBuffs }, quiet));

export const pushForge = (sessionId: string) =>
	run(post<PushResult>(`${BASE}/session/${sessionId}/push`, {}, quiet));

export const bankForge = (sessionId: string) =>
	run(post<BankResult>(`${BASE}/session/${sessionId}/bank`, {}, quiet));

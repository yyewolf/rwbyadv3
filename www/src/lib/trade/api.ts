// The trades API. Errors carry a short friendly sentence from the server: the
// helpers return it for the screen to show as it is, instead of a toast the
// Activity does not render.
import { get, post } from '../request';
import { quiet, settle } from '../result';
import type { Draft, Inbox, Intent, OfferView, PickerCard } from './types';

const BASE = '/apis/trades';

const body = (d: Draft) => ({
	give: d.give,
	get: d.get,
	giveLiens: d.giveLiens,
	getLiens: d.getLiens
});

export const getInbox = () => settle(get<Inbox>(`${BASE}/inbox`, quiet));

/** Where a /trade or an offer DM launched this Activity instance to land; it answers once. */
export async function takeIntent(instance: string): Promise<Intent | null> {
	const q = new URLSearchParams({ instance });
	const res = await get<{ intent: Intent | null }>(`${BASE}/intent?${q}`, quiet);
	return res.meta?.success === false ? null : (res.data?.intent ?? null);
}

export const getOffer = (id: string) => settle(get<OfferView>(`${BASE}/offer/${id}`, quiet));
export const myCards = () => settle(get<PickerCard[]>(`${BASE}/self/cards`, quiet));
export const theirCards = (playerId: string) =>
	settle(get<PickerCard[]>(`${BASE}/cards/${playerId}`, quiet));

export const createOffer = (playerId: string, d: Draft) =>
	settle(post<OfferView>(`${BASE}/${playerId}`, body(d), quiet));
export const counterOffer = (id: string, d: Draft) =>
	settle(post<OfferView>(`${BASE}/offer/${id}/counter`, body(d), quiet));
export const answerOffer = (id: string, action: 'accept' | 'decline' | 'cancel') =>
	settle(post<OfferView>(`${BASE}/offer/${id}/${action}`, undefined, quiet));

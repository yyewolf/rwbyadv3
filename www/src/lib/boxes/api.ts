// The boxes API. Errors carry a short friendly sentence from the server: the
// helpers return it for the screen to show as it is, instead of a toast the
// Activity does not render.
import { get, post } from '../request';
import { quiet, settle } from '../result';
import type { Opened, Shelf } from './types';

const BASE = '/apis/boxes';

export const getShelf = () => settle(get<Shelf>(BASE, quiet));

/** Opens boxes in the Activity instance; a /open launch of it announces big pulls. */
export const openBoxes = (kind: string, count: number, instance: string) =>
	settle(post<Opened>(`${BASE}/open`, { kind, count, instance }, quiet));

/** Whether a /open launched this Activity instance; it answers true once. */
export async function takeLanding(instance: string): Promise<boolean> {
	const q = new URLSearchParams({ instance });
	const res = await get<{ land: boolean }>(`${BASE}/intent?${q}`, quiet);
	return res.meta?.success === false ? false : (res.data?.land ?? false);
}

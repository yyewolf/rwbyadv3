// The boxes API. Errors carry a short friendly sentence from the server: the
// helpers return it for the screen to show as it is, instead of a toast the
// Activity does not render.
import { get, post } from '../request';
import type { Opened, Shelf } from './types';

const BASE = '/apis/boxes';
const quiet = { notifyOnError: false };

export type Result<T> = { ok: true; data: T } | { ok: false; error: string };

async function run<T>(
	p: Promise<{ meta: { success: boolean }; data: T; error?: { message?: string } }>
): Promise<Result<T>> {
	const res = await p;
	if (res.meta?.success === false || res.data == null) {
		return { ok: false, error: res.error?.message || 'Something went wrong. Try again.' };
	}
	return { ok: true, data: res.data };
}

export const getShelf = () => run(get<Shelf>(BASE, quiet));

export const openBoxes = (kind: string, count: number) =>
	run(post<Opened>(`${BASE}/open`, { kind, count }, quiet));

/** Whether the Activity landed from a /open; the server forgets it once read. */
export async function takeLanding(): Promise<boolean> {
	const res = await get<{ land: boolean }>(`${BASE}/intent`, quiet);
	return res.meta?.success === false ? false : (res.data?.land ?? false);
}

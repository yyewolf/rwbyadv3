import type { Response } from './types';

/** An API call's answer, or the sentence the screen shows in its place. */
export type Result<T> = { ok: true; data: T } | { ok: false; error: string };

/** For the calls whose screen shows the error itself, not a toast. */
export const quiet = { notifyOnError: false };

const FALLBACK = 'Something went wrong. Try again.';

/**
 * Settles a request. Some endpoints answer the envelope, others plain JSON:
 * without a meta, the body is the data itself.
 */
export async function settle<T>(request: Promise<Response<T>>): Promise<Result<T>> {
	const res = await request;
	if (res.meta?.success === false || res.error != null) {
		return { ok: false, error: res.error?.message || FALLBACK };
	}
	if (res.data != null) return { ok: true, data: res.data };
	if (res.meta != null) return { ok: false, error: FALLBACK };
	return { ok: true, data: res as unknown as T };
}

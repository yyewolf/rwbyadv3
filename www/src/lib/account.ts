import { get } from './request';

/** The logged in player, as GET /apis/auth/me answers them. */
export type Me = { id: string; name: string };

/** Who is logged in on the web, or null for nobody or when the check fails. */
export async function getMe(): Promise<Me | null> {
	const res = await get<{ player: Me | null }>('/apis/auth/me', { notifyOnError: false });
	return res.meta?.success === false ? null : (res.data?.player ?? null);
}

/** Where to sign in with Discord: back to the market afterwards. */
export const signInHref = '/auth/discord/?w=market';

/** Where to sign out from path: the browser comes back to it. */
export function signOutHref(path: string): string {
	return `/auth/logout?to=${encodeURIComponent(path)}`;
}

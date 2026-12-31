import { afterEach, describe, expect, it, vi } from 'vitest';
import { connectActivity, NoPlayerError, SuspendedError } from './discord';

// A fetch that answers each path from a table, recording the calls.
function fakeFetch(routes: Record<string, { status: number; body: unknown }>) {
	const calls: { url: string; body: unknown }[] = [];
	const fn = vi.fn(async (url: string, init?: RequestInit) => {
		calls.push({ url, body: init?.body ? JSON.parse(String(init.body)) : undefined });
		const r = routes[url];
		if (!r) return new Response('{}', { status: 404 });
		return new Response(JSON.stringify(r.body), { status: r.status });
	});
	return { fn, calls };
}

afterEach(() => {
	vi.unstubAllGlobals();
});

describe('connectActivity in a dev browser', () => {
	it('logs a known player straight in', async () => {
		vi.stubGlobal('window', { location: { search: '?dev=42' } });
		const { fn } = fakeFetch({
			'/apis/activity/config': { status: 200, body: { clientId: 'app', dev: true } },
			'/apis/activity/dev-login': { status: 200, body: { session: 's42' } }
		});
		vi.stubGlobal('fetch', fn);

		const s = await connectActivity();
		expect(s.session).toBe('s42');
		expect(s.playerId).toBe('42');
	});

	it('says a suspended player is suspended', async () => {
		vi.stubGlobal('window', { location: { search: '?dev=42' } });
		const { fn } = fakeFetch({
			'/apis/activity/config': { status: 200, body: { clientId: 'app', dev: true } },
			'/apis/activity/dev-login': { status: 403, body: { error: 'suspended' } }
		});
		vi.stubGlobal('fetch', fn);
		expect(await connectActivity().catch((e) => e)).toBeInstanceOf(SuspendedError);
	});

	it('offers to begin an unknown player, then logs them in', async () => {
		vi.stubGlobal('window', { location: { search: '?dev=77' } });
		const { fn, calls } = fakeFetch({
			'/apis/activity/config': { status: 200, body: { clientId: 'app', dev: true } },
			'/apis/activity/dev-login': { status: 404, body: { error: 'no_player' } },
			'/apis/activity/dev-begin': { status: 200, body: { session: 's77', welcomeBack: '' } }
		});
		vi.stubGlobal('fetch', fn);

		const err = await connectActivity().catch((e) => e);
		expect(err).toBeInstanceOf(NoPlayerError);
		// Nothing is created until the welcome's button runs begin.
		expect(calls.some((c) => c.url === '/apis/activity/dev-begin')).toBe(false);

		const res = await (err as NoPlayerError).begin();
		expect(res.session.session).toBe('s77');
		expect(res.session.playerId).toBe('77');
		expect(res.welcomeBack).toBe('');
		expect(calls.find((c) => c.url === '/apis/activity/dev-begin')?.body).toEqual({
			playerId: '77'
		});
	});
});

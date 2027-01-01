import { afterEach, expect, it, vi } from 'vitest';
import { getAuctions } from './api';

afterEach(() => vi.unstubAllGlobals());

it('sends the filters it is given, and only those', async () => {
	const fetch = vi.fn(async (_url: string) => Response.json({ data: [], pagination: {} }));
	vi.stubGlobal('fetch', fetch);

	await getAuctions({ query: 'team rwby', minPrice: null, maxPrice: 500, sort: 'bids' }, 2);

	const url = new URL(fetch.mock.calls[0][0], 'http://x');
	expect(url.pathname).toBe('/apis/market/auctions');
	expect(Object.fromEntries(url.searchParams)).toEqual({
		query: 'team rwby',
		p: '2',
		sort: 'bids',
		max_price: '500'
	});
});

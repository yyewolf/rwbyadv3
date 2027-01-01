import { describe, expect, it, vi } from 'vitest';
import type { PaginatedResponse } from '../types';
import { PagedSearch } from './paged.svelte';

type Item = { id: string };

const page = (ids: string[], has_next = false) =>
	({ data: ids.map((id) => ({ id })), pagination: { has_next } }) as PaginatedResponse<Item>;

const ids = (s: PagedSearch<Item, string>) => s.items.map((item) => item.id);

describe('PagedSearch', () => {
	it('adds pages of the same search, each item once', async () => {
		const fetch = vi.fn(async (_: string, n: number) =>
			n === 1 ? page(['a', 'b'], true) : page(['b', 'c'])
		);
		const s = new PagedSearch<Item, string>(fetch);
		await s.start('ruby');
		await s.more();
		expect(ids(s)).toEqual(['a', 'b', 'c']);
		expect(fetch).toHaveBeenLastCalledWith('ruby', 2);

		await s.more();
		expect(fetch).toHaveBeenCalledTimes(2);
	});

	it('drops the answer to an older search', async () => {
		const answers: Record<string, (p: PaginatedResponse<Item>) => void> = {};
		const s = new PagedSearch<Item, string>((q) => new Promise((done) => (answers[q] = done)));
		const old = s.start('old');
		const current = s.start('new');
		answers.new(page(['new']));
		await current;
		answers.old(page(['old'], true));
		await old;
		expect(ids(s)).toEqual(['new']);
		expect(s.hasNext).toBe(false);
		expect(s.loading).toBe(false);
	});

	it('keeps the items and tells the error when a page fails', async () => {
		const s = new PagedSearch<Item, string>(async (_, n) => {
			if (n === 2) throw new Error('down');
			return page(['a'], true);
		});
		await s.start('');
		await s.more();
		expect(ids(s)).toEqual(['a']);
		expect(s.error).toBe('down');
		expect(s.loading).toBe(false);
	});
});

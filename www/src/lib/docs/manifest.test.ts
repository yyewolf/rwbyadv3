import { describe, expect, it } from 'vitest';
import { existsSync } from 'node:fs';
import { DOC_GROUPS, DOC_PAGES, docHref, docNeighbors } from './manifest.js';

describe('docs manifest', () => {
	it('has a markdown source for every page', () => {
		for (const page of DOC_PAGES) {
			const source = new URL(`../../content/docs/${page.slug}.svx`, import.meta.url).pathname;
			expect(existsSync(source), `${page.slug}.svx missing`).toBe(true);
		}
	});

	it('uses each slug once and files the page in a real group', () => {
		const slugs = DOC_PAGES.map((p) => p.slug);
		expect(new Set(slugs).size).toBe(slugs.length);
		for (const page of DOC_PAGES) {
			expect(DOC_GROUPS).toContain(page.group);
		}
	});

	it('walks the pages in manifest order', () => {
		const { prev, next } = docNeighbors('start');
		expect(prev).toBeUndefined();
		expect(next?.slug).toBe(DOC_PAGES[1].slug);

		const last = DOC_PAGES[DOC_PAGES.length - 1];
		expect(docNeighbors(last.slug).next).toBeUndefined();
	});

	it('links docs pages with the trailing slash every route here serves', () => {
		expect(docHref('start')).toBe('/docs/start/');
	});
});

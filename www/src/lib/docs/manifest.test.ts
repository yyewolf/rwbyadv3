import { describe, expect, it } from 'vitest';
import { existsSync } from 'node:fs';
import {
	DEV_DOC_GROUPS,
	DEV_DOC_PAGES,
	DOC_GROUPS,
	DOC_PAGES,
	devDocHref,
	devDocNeighbors,
	docHref,
	docNeighbors
} from './manifest.js';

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

	it('has a markdown source for every developer page', () => {
		for (const page of DEV_DOC_PAGES) {
			const source = new URL(`../../content/docs/developer/${page.slug}.svx`, import.meta.url)
				.pathname;
			expect(existsSync(source), `developer/${page.slug}.svx missing`).toBe(true);
		}
	});

	it('files every developer page once, in a real developer group', () => {
		const slugs = DEV_DOC_PAGES.map((p) => p.slug);
		expect(new Set(slugs).size).toBe(slugs.length);
		for (const page of DEV_DOC_PAGES) {
			expect(DEV_DOC_GROUPS).toContain(page.group);
		}
	});

	it('serves the developer docs under /docs/developer/', () => {
		expect(devDocHref('overview')).toBe('/docs/developer/overview/');
		expect(devDocNeighbors(DEV_DOC_PAGES[0].slug).prev).toBeUndefined();
		expect(devDocNeighbors(DEV_DOC_PAGES[0].slug).next?.slug).toBe(DEV_DOC_PAGES[1].slug);
	});

	it('keeps the developer folder out of the guide slugs', () => {
		expect(DOC_PAGES.map((p) => p.slug)).not.toContain('developer');
	});
});

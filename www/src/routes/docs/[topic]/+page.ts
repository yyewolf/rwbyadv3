import { error } from '@sveltejs/kit';
import { DOC_PAGES, docNeighbors } from '#lib/docs/manifest.js';
import type { EntryGenerator, PageLoad } from './$types';

export const entries: EntryGenerator = () => DOC_PAGES.map((p) => ({ topic: p.slug }));

export const load: PageLoad = ({ params }) => {
	const doc = DOC_PAGES.find((p) => p.slug === params.topic);
	if (!doc) error(404, 'There is no doc with that name.');
	return { slug: doc.slug, title: doc.title, neighbors: docNeighbors(doc.slug) };
};

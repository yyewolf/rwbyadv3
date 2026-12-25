import { error } from '@sveltejs/kit';
import { DEV_DOC_PAGES, devDocNeighbors } from '#lib/docs/manifest.js';
import type { EntryGenerator, PageLoad } from './$types';

export const entries: EntryGenerator = () => DEV_DOC_PAGES.map((p) => ({ topic: p.slug }));

export const load: PageLoad = ({ params }) => {
	const doc = DEV_DOC_PAGES.find((p) => p.slug === params.topic);
	if (!doc) error(404, 'There is no developer doc with that name.');
	return {
		slug: doc.slug,
		title: doc.title,
		blurb: doc.blurb,
		neighbors: devDocNeighbors(doc.slug)
	};
};

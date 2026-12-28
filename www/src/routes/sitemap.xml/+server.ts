import { DEV_DOC_PAGES, DOC_PAGES } from '#lib/docs/manifest.js';
import { SITE_URL } from '#lib/site.js';

// Generated at build time from the docs manifest, so the sitemap never
// drifts from the pages that actually exist.
export const prerender = true;

export const GET = () => {
	const urls = [
		{ path: '/', priority: '1.0' },
		{ path: '/docs/', priority: '0.8' },
		...DOC_PAGES.map((page) => ({ path: `/docs/${page.slug}/`, priority: '0.6' })),
		{ path: '/docs/developer/', priority: '0.4' },
		...DEV_DOC_PAGES.map((page) => ({ path: `/docs/developer/${page.slug}/`, priority: '0.3' })),
		{ path: '/market/', priority: '0.8' },
		{ path: '/stats/', priority: '0.5' },
		{ path: '/changelog/', priority: '0.5' },
		{ path: '/tos/', priority: '0.2' },
		{ path: '/privacy/', priority: '0.2' }
	];

	const body = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${urls
	.map(
		({ path, priority }) =>
			`\t<url><loc>${SITE_URL}${path}</loc><priority>${priority}</priority></url>`
	)
	.join('\n')}
</urlset>
`;

	return new Response(body, {
		headers: { 'content-type': 'application/xml' }
	});
};

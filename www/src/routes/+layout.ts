import { redirect } from '@sveltejs/kit';

export const prerender = true;
export const ssr = false;
export const trailingSlash = 'always';

// Discord opens the Activity at its URL mapping's root, with a frame_id in
// the query. The Go server redirects that to /activity/, but Discord's proxy
// may follow the redirect itself and leave the iframe at /: the app would
// then route to the landing page. Send it to the Activity here too.
export const load = () => {
	if (
		typeof window !== 'undefined' &&
		location.pathname === '/' &&
		new URLSearchParams(location.search).has('frame_id')
	) {
		redirect(307, `/activity/${location.search}`);
	}
};

import tailwindcss from '@tailwindcss/vite';
import adapter from '@sveltejs/adapter-static';
import { mdsvex } from 'mdsvex';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';
import { devCdn } from './dev-cdn.ts';

// The fight server behind /activity/live-preview/; the page says how to run it.
const livePreview = process.env.LIVE_PREVIEW;

const isBuildDev = process.argv.includes('--outDir=build-dev');

export default defineConfig({
	server: livePreview ? { proxy: { '/apis/arena/ws': { target: livePreview, ws: true } } } : {},
	plugins: [
		devCdn(),
		tailwindcss(),
		// Docs pages are .svx markdown. mdsvex 1.x is a vite plugin that
		// compiles them to Svelte components before the kit sees them.
		mdsvex({
			extensions: ['.svx']
		}),
		sveltekit({
			adapter: adapter({
				precompress: true,
				pages: isBuildDev ? 'build-dev' : 'build'
			}),
			// The prerenderer verifies every link and asset it finds. /invite and
			// /cdn/** resolve on the Go server in every real deployment and 404
			// during the static build, so let those through and fail on the rest.
			prerender: {
				handleHttpError: ({ path, message }) => {
					if (path === '/invite' || path.startsWith('/cdn/')) return;
					throw new Error(message);
				}
			}
		})
	]
});

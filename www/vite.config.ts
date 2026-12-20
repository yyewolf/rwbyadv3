import tailwindcss from '@tailwindcss/vite';
import adapter from '@sveltejs/adapter-static';
import { mdsvex } from 'mdsvex';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';
import { devCdn } from './dev-cdn.ts';

const isBuildDev = process.argv.includes('--outDir=build-dev');

export default defineConfig({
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
			})
		})
	]
});

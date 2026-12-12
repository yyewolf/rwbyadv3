import tailwindcss from '@tailwindcss/vite';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

const isBuildDev = process.argv.includes('--outDir=build-dev');

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			adapter: adapter({
				precompress: true,
				pages: isBuildDev ? 'build-dev' : 'build'
			})
		})
	]
});

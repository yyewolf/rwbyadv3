import adapter from '@sveltejs/adapter-static';
import tailwindcss from '@tailwindcss/vite';
import { sveltekit } from '@sveltejs/kit/vite';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [
    tailwindcss(),
    sveltekit({
      adapter: adapter(),
      preprocess: vitePreprocess(),
      prerender: {
        // The TopNav and NavBar playground links to made up /demo/ paths
        // that its click handler routes in place; only those may 404.
        handleHttpError: ({ path, referrer, message }) => {
          if (path.startsWith('/demo/') && referrer === '/components') return;
          throw new Error(message);
        }
      }
    })
  ]
});

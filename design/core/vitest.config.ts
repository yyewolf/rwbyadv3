import { svelte } from '@sveltejs/vite-plugin-svelte';
import { svelteTesting } from '@testing-library/svelte/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
  plugins: [svelte(), svelteTesting({ autoCleanup: false })],
  test: {
    environment: 'jsdom',
    // The plugin's own setup file resolves to the realpath of the shared
    // node_modules, which vite cannot import from here; keep cleanup in-repo.
    setupFiles: ['./tests/setup.ts'],
  },
});

import type { Component } from 'svelte';

// Every docs page compiles to a Svelte component at build time. The manifest
// decides which slugs exist; this picks the matching source file.
const modules = import.meta.glob('/src/content/docs/*.svx', { eager: true });

export function docComponent(slug: string): Component | undefined {
	const mod = modules[`/src/content/docs/${slug}.svx`] as { default?: Component } | undefined;
	return mod?.default;
}

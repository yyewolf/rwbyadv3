import type { Component } from 'svelte';

// Every docs page compiles to a Svelte component at build time. The manifest
// decides which slugs exist; this picks the matching source file. The guide
// glob is not recursive, so the developer pages in their own folder never
// shadow a guide slug.
const modules = import.meta.glob('/src/content/docs/*.svx', { eager: true });
const devModules = import.meta.glob('/src/content/docs/developer/*.svx', { eager: true });

export function docComponent(slug: string): Component | undefined {
	const mod = modules[`/src/content/docs/${slug}.svx`] as { default?: Component } | undefined;
	return mod?.default;
}

export function devDocComponent(slug: string): Component | undefined {
	const mod = devModules[`/src/content/docs/developer/${slug}.svx`] as
		{ default?: Component } | undefined;
	return mod?.default;
}

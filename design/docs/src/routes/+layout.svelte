<script lang="ts">
	import { page } from '$app/state';
	import { TopNav } from '@rwby/design-core';
	import '../app.css';

	const links = [
		{ href: '/', label: 'Home' },
		{ href: '/foundations/color', label: 'Color' },
		{ href: '/foundations/type', label: 'Type' },
		{ href: '/foundations/motion', label: 'Motion' },
		{ href: '/components', label: 'Components' },
		{ href: '/patterns', label: 'Patterns' },
		{ href: '/kitchen-sink', label: 'Kitchen Sink' }
	];

	let { children } = $props();
</script>

<!-- The style guide wears the kit's own header. -->
<TopNav items={links} path={page.url.pathname} width="full" collapse="lg" skipTo="#main" label="Style guide">
	{#snippet brand()}
		<span class="flex items-baseline gap-2 font-display text-base font-bold tracking-tight">
			<span class="text-[var(--ra-torch)]">RWBY Adventures</span>
			<span class="hidden text-xs font-semibold uppercase tracking-widest text-[var(--ra-ink-faint)] lg:inline"
				>Design system</span
			>
		</span>
	{/snippet}
</TopNav>

<main id="main" class="mx-auto max-w-5xl px-6 py-12">
	{@render children()}
</main>

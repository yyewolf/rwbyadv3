<script lang="ts">
	import { page } from '$app/state';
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

<nav
	class="sticky top-0 z-20 flex flex-wrap items-center gap-x-6 gap-y-2 border-b border-[var(--ra-line)] bg-[color-mix(in_oklab,var(--ra-surface)_85%,transparent)] px-6 py-3 backdrop-blur"
>
	<a
		href="/"
		class="flex items-baseline gap-2 font-display text-base font-bold tracking-tight text-[var(--ra-ink-hi)]"
	>
		<span class="text-[var(--ra-torch)]">RWBY Adventures</span>
		<span class="text-xs font-semibold uppercase tracking-widest text-[var(--ra-ink-faint)]">Design system</span>
	</a>
	<ul class="flex flex-wrap items-center gap-1">
		{#each links as link (link.href)}
			<li>
				<a
					href={link.href}
					aria-current={page.url.pathname === link.href ? 'page' : undefined}
					class="rounded-[var(--ra-radius-sm)] px-2 py-1 text-xs font-body transition-colors duration-150 hover:bg-[var(--ra-canvas-3)] hover:text-[var(--ra-ink-hi)] {page
						.url.pathname ===
					link.href
						? 'bg-[var(--ra-canvas-3)] font-semibold text-[var(--ra-ink-hi)]'
						: 'text-[var(--ra-ink-lo)]'}"
				>
					{link.label}
				</a>
			</li>
		{/each}
	</ul>
</nav>

<main class="mx-auto max-w-5xl px-6 py-12">
	{@render children()}
</main>

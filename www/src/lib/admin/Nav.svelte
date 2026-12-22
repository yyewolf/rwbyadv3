<script lang="ts">
	import { page } from '$app/state';

	const items = [
		{ name: 'Overview', href: '/admin/monitoring/' },
		{ name: 'Economy', href: '/admin/monitoring/economy/' },
		{ name: 'Alt farming', href: '/admin/monitoring/alts/' },
		{ name: 'Players', href: '/admin/monitoring/players/' },
		{ name: 'Activity', href: '/admin/monitoring/activity/' },
		{ name: 'Onboarding', href: '/admin/monitoring/onboarding/' },
		{ name: 'Cards', href: '/admin/monitoring/cards/' },
		{ name: 'Market', href: '/admin/monitoring/market/' },
		{ name: 'Health', href: '/admin/monitoring/health/' },
		{ name: 'Events', href: '/admin/monitoring/events/' }
	];

	// Overview matches exactly; the other sections match by prefix, so a
	// drill-down page keeps its section lit.
	function isActive(href: string): boolean {
		const path = page.url.pathname;
		return href === '/admin/monitoring/' ? path === href : path.startsWith(href);
	}
</script>

<nav
	aria-label="Monitoring sections"
	class="border-line bg-surface shrink-0 border-b md:sticky md:top-0 md:h-screen md:w-56 md:border-r md:border-b-0"
>
	<div
		class="flex gap-1 overflow-x-auto px-3 py-2 md:flex-col md:gap-0.5 md:overflow-visible md:py-4"
	>
		<span
			class="font-display text-torch hidden px-2 pb-2 text-xs font-bold tracking-widest uppercase md:block"
		>
			Monitoring
		</span>
		{#each items as item (item.href)}
			<a
				href={item.href}
				aria-current={isActive(item.href) ? 'page' : undefined}
				class="font-display rounded-[var(--ra-radius-md)] px-2.5 py-1.5 text-sm font-semibold whitespace-nowrap transition-colors duration-150 ease-[var(--ra-ease-out)] {isActive(
					item.href
				)
					? 'text-torch-bright bg-[color-mix(in_oklab,var(--ra-torch)_14%,transparent)]'
					: 'text-ink-lo hover:text-ink-hi'}"
			>
				{item.name}
			</a>
		{/each}
	</div>
</nav>

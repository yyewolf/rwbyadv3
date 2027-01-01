<script lang="ts">
	import { page } from '$app/state';
	import { NavBar, type NavItem } from '@rwby/design-core';

	// Manage and Overview match exactly; the other sections match by prefix, so a
	// drill-down page keeps its section lit.
	const items: NavItem[] = [
		{ label: 'Manage', href: '/admin/', match: 'exact' },
		{ label: 'Give to everyone', href: '/admin/everyone/' },
		{ label: 'Community hunts', href: '/admin/hunts/' },
		{ label: 'Overview', href: '/admin/monitoring/', match: 'exact' },
		{ label: 'Economy', href: '/admin/monitoring/economy/' },
		{ label: 'Alt farming', href: '/admin/monitoring/alts/' },
		{ label: 'Players', href: '/admin/monitoring/players/' },
		{ label: 'Activity', href: '/admin/monitoring/activity/' },
		{ label: 'Onboarding', href: '/admin/monitoring/onboarding/' },
		{ label: 'Cards', href: '/admin/monitoring/cards/' },
		{ label: 'Market', href: '/admin/monitoring/market/' },
		{ label: 'Health', href: '/admin/monitoring/health/' },
		{ label: 'Events', href: '/admin/monitoring/events/' }
	];
</script>

<!-- A sideways bar pinned to the top on phones, a sidebar from md up. -->
<NavBar
	{items}
	path={page.url.pathname}
	label="Administration sections"
	title="Administration"
	orientation="responsive"
	class="border-line bg-surface sticky top-0 z-30 shrink-0 border-b px-3 py-2 md:h-screen md:w-56 md:overflow-y-auto md:border-r md:border-b-0 md:py-4"
/>

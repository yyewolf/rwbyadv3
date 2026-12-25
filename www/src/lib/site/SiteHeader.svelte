<!--
	The one header every public page wears: brand, the market, the player
	guide and the invite. Stats, changelog and developer docs live in
	SiteFooter. Pages with their own account or tools pass them through
	wideActions (the bar, from lg up) and menu (the foot of the menu below
	lg). The links fold into the menu below lg: with the invite and an
	account beside them they do not fit a tablet.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import { Button, TopNav, type NavItem } from '@rwby/design-core';
	import Mark from '#lib/brand/Mark.svelte';

	let {
		wideActions,
		menu: pageMenu,
		width = 'lg'
	}: { wideActions?: Snippet; menu?: Snippet; width?: 'md' | 'lg' | 'xl' | 'full' } = $props();

	// The Go server redirects /invite to the bot's OAuth authorize URL.
	const INVITE_URL = '/invite';

	const ITEMS: NavItem[] = [
		{ label: 'Market', href: '/market/' },
		{ label: 'Guide', href: '/docs/' }
	];

	// The developer docs sit under /docs/ but belong to the footer: on their
	// pages no header item is current.
	const path = $derived(page.url.pathname.startsWith('/docs/developer/') ? '' : page.url.pathname);
</script>

<TopNav items={ITEMS} {path} {width} {wideActions} collapse="lg" skipTo="#main">
	{#snippet brand()}
		<!-- The wordmark names the link; the mark beside it is decoration. -->
		<span class="shrink-0" aria-hidden="true"><Mark id="rose" size={28} /></span>
		<span class="font-display text-ink-hi text-lg font-bold tracking-tight whitespace-nowrap">
			RWBY <span class="text-torch">Adventures</span>
		</span>
	{/snippet}
	{#snippet actions()}
		<!-- The invite folds into the menu on phones, where the bar has no room. -->
		<!-- A wrapper hides it: a display class on the button would fight its own. -->
		<div class="hidden sm:block">
			<Button href={INVITE_URL} size="sm">Add to Discord</Button>
		</div>
	{/snippet}
	{#snippet menu()}
		{@render pageMenu?.()}
		<Button href={INVITE_URL} class="w-full sm:hidden">Add to Discord</Button>
	{/snippet}
</TopNav>

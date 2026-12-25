<script lang="ts">
	import { onMount } from 'svelte';
	import { gsap } from 'gsap';
	import { ScrollTrigger } from 'gsap/ScrollTrigger';
	import { NavBar, Toaster, type NavItem } from '@rwby/design-core';
	import { marketSSE } from '#lib/sseClient.js';
	import { page } from '$app/state';
	import { getMe, signInHref, signOutHref, type Me } from '#lib/account.js';
	import SiteHeader from '#lib/site/SiteHeader.svelte';

	// The market grids drive their entrance with ScrollTrigger.
	gsap.registerPlugin(ScrollTrigger);

	let { children } = $props();
	let searchQuery = $state('');
	// Who is signed in: undefined while the check runs, so the header shows
	// neither button until it knows.
	let me = $state<Me | null | undefined>(undefined);
	// Signing out comes back to the page it was clicked on.
	let signOut = $derived(signOutHref(page.url.pathname));

	const SECTIONS: NavItem[] = [
		{ label: 'Home', href: '/market/' },
		{ label: 'Listings', href: '/market/listings/' },
		{ label: 'Auctions', href: '/market/auctions/' }
	];

	// The account links wear the kit's ghost button.
	const accountLink =
		'font-display bg-surface border-line text-ink rounded-[var(--ra-radius-md)] border px-3 py-1.5 text-xs font-semibold tracking-wider uppercase transition duration-150 ease-[var(--ra-ease-out)] hover:brightness-110';

	// The section bar holds the market's single search field: the pages
	// listen for the 'search' event on document.
	function handleSearchInput(event: Event) {
		document.dispatchEvent(
			new CustomEvent('search', {
				detail: { query: (event.target as HTMLInputElement).value }
			})
		);
	}

	onMount(() => {
		marketSSE.connect();
		getMe().then((player) => (me = player));
	});
</script>

<div class="ra-backdrop font-body min-h-screen">
	<!-- Toasts, rendered by the design system -->
	<Toaster />

	<SiteHeader width="xl">
		{#snippet wideActions()}
			<!-- Account: who is signed in, and the way in or out. Below lg it
			     sits in the menu instead. -->
			{#if me !== undefined}
				<div class="flex items-center gap-3">
					{#if me}
						<span class="text-ink-lo max-w-[10rem] truncate text-sm" title="Signed in as {me.name}">
							<span class="bg-success mr-1.5 inline-block h-2 w-2 rounded-full" aria-hidden="true"
							></span>
							{me.name}
						</span>
						<a href={signOut} data-sveltekit-reload class={accountLink}>Sign out</a>
					{:else}
						<a href={signInHref} data-sveltekit-reload class={accountLink}>Sign in</a>
					{/if}
				</div>
			{/if}
		{/snippet}
		{#snippet menu()}
			{#if me !== undefined}
				<div class="mb-3 flex items-center justify-between gap-3 px-2">
					{#if me}
						<span class="text-ink-lo min-w-0 truncate text-sm">
							<span class="bg-success mr-1.5 inline-block h-2 w-2 rounded-full" aria-hidden="true"
							></span>
							{me.name}
						</span>
						<a href={signOut} data-sveltekit-reload class={accountLink}>Sign out</a>
					{:else}
						<span class="text-ink-lo text-sm">Not signed in</span>
						<a href={signInHref} data-sveltekit-reload class={accountLink}>Sign in with Discord</a>
					{/if}
				</div>
			{/if}
		{/snippet}
	</SiteHeader>

	<!-- Market sections and search. The search wraps under the sections on
	     phones so neither gets squeezed. -->
	<div class="border-line border-b">
		<div
			class="mx-auto flex max-w-7xl flex-col gap-2 px-4 py-2 sm:flex-row sm:items-center sm:gap-4 sm:px-6 lg:px-8"
		>
			<NavBar
				items={SECTIONS}
				path={page.url.pathname}
				label="Market sections"
				class="min-w-0 flex-1"
			/>
			<div class="relative w-full sm:max-w-xs">
				<label for="search" class="sr-only">Search</label>
				<div class="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-3">
					<svg
						class="text-ink-faint h-5 w-5"
						xmlns="http://www.w3.org/2000/svg"
						viewBox="0 0 20 20"
						fill="currentColor"
						aria-hidden="true"
					>
						<path
							fill-rule="evenodd"
							d="M8 4a4 4 0 100 8 4 4 0 000-8zM2 8a6 6 0 1110.89 3.476l4.817 4.817a1 1 0 01-1.414 1.414l-4.816-4.816A6 6 0 012 8z"
							clip-rule="evenodd"
						/>
					</svg>
				</div>
				<input
					bind:value={searchQuery}
					oninput={handleSearchInput}
					id="search"
					name="search"
					type="search"
					placeholder="Search cards, listings, auctions..."
					class="bg-surface text-ink placeholder:text-ink-faint border-line focus:border-torch w-full rounded-[var(--ra-radius-md)] border py-2 pr-3 pl-10 text-sm transition-colors duration-150 ease-[var(--ra-ease-out)] focus:outline-none"
				/>
			</div>
		</div>
	</div>

	<main id="main" class="mx-auto max-w-7xl px-4 pt-8 pb-10 sm:px-6 lg:px-8">
		{@render children()}
	</main>

	<!-- Footer -->
	<footer class="border-line w-full border-t">
		<div class="mx-auto max-w-7xl px-4 py-10 sm:px-6 lg:px-8">
			<div class="flex flex-col items-start justify-between gap-8 md:flex-row">
				<div class="max-w-md">
					<span class="font-display text-torch text-xl font-bold">RWBYzon</span>
					<p class="text-ink-faint mt-2 text-sm">
						The player-run market for RWBY cards. Find rare pulls, complete your collection and
						trade with other hunters.
					</p>
				</div>
				<div>
					<h3
						class="font-display text-ink-faint text-[10px] font-semibold tracking-wider uppercase"
					>
						Resources
					</h3>
					<ul role="list" class="mt-4 space-y-2">
						<li>
							<a href="/docs/" class="text-ink-lo hover:text-torch text-sm"> Guide </a>
						</li>
					</ul>
				</div>
			</div>
			<div class="border-line mt-10 border-t pt-6">
				<p class="text-ink-faint text-center text-sm">
					© {new Date().getFullYear()} RWBY Adventures
				</p>
			</div>
		</div>
	</footer>
</div>

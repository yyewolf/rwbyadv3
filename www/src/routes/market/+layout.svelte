<script lang="ts">
	import { onMount } from 'svelte';
	import { gsap } from 'gsap';
	import { ScrollTrigger } from 'gsap/ScrollTrigger';
	import { Toaster } from '@rwby/design-core';
	import { marketSSE } from '#lib/sseClient.js';

	// Register GSAP plugins
	gsap.registerPlugin(ScrollTrigger);

	let { children } = $props();
	let isMenuOpen = $state(false);
	let searchQuery = $state('');
	let subroute = $state('market');

	// References for animation
	let navbar: HTMLElement;
	let logoText: HTMLElement;
	let navLinks: HTMLElement;
	let searchBar: HTMLElement;
	let mainContent: HTMLElement;

	let menuItems = [
		{ name: 'Home', href: '/market/', active: () => subroute === 'market' || subroute === 'home' },
		{ name: 'Listings', href: '/market/listings/', active: () => subroute === 'listings' },
		{ name: 'Auctions', href: '/market/auctions/', active: () => subroute === 'auctions' }
	];

	function toggleMenu() {
		isMenuOpen = !isMenuOpen;
	}

	// The navbar is the market's single search field: the pages listen for the
	// debounced 'search' event on document.
	function handleSearchInput(event: Event) {
		document.dispatchEvent(
			new CustomEvent('search', {
				detail: { query: (event.target as HTMLInputElement).value }
			})
		);
	}

	onMount(() => {
		// Initial animations when the page loads
		const timeline = gsap.timeline({ defaults: { ease: 'power2.out' } });

		marketSSE.connect();

		// Check from URL to set subroute
		const path = window.location.pathname;
		if (path.includes('/market/listings')) {
			subroute = 'listings';
		} else if (path.includes('/market/auctions')) {
			subroute = 'auctions';
		} else {
			subroute = 'market';
		}

		timeline
			.fromTo(navbar, { y: -100, opacity: 0 }, { y: 0, opacity: 1, duration: 0.8 })
			.fromTo(logoText, { x: -20, opacity: 0 }, { x: 0, opacity: 1, duration: 0.5 }, '-=0.5')
			.fromTo(
				navLinks?.children || [],
				{ y: -20, opacity: 0 },
				{ y: 0, opacity: 1, stagger: 0.1, duration: 0.3 },
				'-=0.3'
			)
			.fromTo(searchBar, { opacity: 0, y: -10 }, { opacity: 1, y: 0, duration: 0.5 }, '-=0.2')
			.fromTo(mainContent, { opacity: 0 }, { opacity: 1, duration: 0.5 }, '-=0.3');
	});
</script>

<div class="ra-backdrop font-body min-h-screen">
	<!-- Toasts, rendered by the design system -->
	<Toaster />

	<!-- Navigation -->
	<nav
		bind:this={navbar}
		class="border-line fixed top-0 z-50 w-full border-b bg-[rgb(18_10_28/0.85)] backdrop-blur"
	>
		<div class="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
			<div class="flex h-16 items-center justify-between gap-4">
				<!-- Logo and brand -->
				<div class="flex items-center gap-2">
					<span
						bind:this={logoText}
						class="font-display text-torch text-xl font-bold tracking-tight"
					>
						RWBYzon
					</span>

					<!-- Desktop navigation links -->
					<div class="hidden items-center md:flex" bind:this={navLinks}>
						{#each menuItems as item (item.name)}
							<a
								href={item.href}
								aria-current={item.active() ? 'page' : undefined}
								class="font-display rounded-none border-b-2 px-3 py-2 text-sm font-semibold tracking-wide transition-colors duration-150 {item.active()
									? 'border-torch text-torch-bright'
									: 'text-ink-lo hover:text-ink-hi border-transparent'}"
							>
								{item.name}
							</a>
						{/each}
					</div>
				</div>

				<!-- Search -->
				<div class="flex flex-1 items-center justify-end lg:justify-end">
					<div bind:this={searchBar} class="relative w-full max-w-xs">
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

					<!-- Mobile menu button -->
					<button
						onclick={toggleMenu}
						type="button"
						class="text-ink-lo hover:text-ink-hi ml-2 inline-flex items-center justify-center rounded-[var(--ra-radius-md)] p-2 md:hidden"
						aria-label="Toggle menu"
					>
						{#if isMenuOpen}
							<svg
								class="h-6 w-6"
								xmlns="http://www.w3.org/2000/svg"
								fill="none"
								viewBox="0 0 24 24"
								stroke="currentColor"
								aria-hidden="true"
							>
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M6 18L18 6M6 6l12 12"
								/>
							</svg>
						{:else}
							<svg
								class="h-6 w-6"
								xmlns="http://www.w3.org/2000/svg"
								fill="none"
								viewBox="0 0 24 24"
								stroke="currentColor"
								aria-hidden="true"
							>
								<path
									stroke-linecap="round"
									stroke-linejoin="round"
									stroke-width="2"
									d="M4 6h16M4 12h16M4 18h16"
								/>
							</svg>
						{/if}
					</button>
				</div>
			</div>
		</div>

		<!-- Mobile menu -->
		{#if isMenuOpen}
			<div class="border-line border-t md:hidden">
				<div class="space-y-1 px-2 pt-2 pb-3">
					{#each menuItems as item (item.name)}
						<a
							href={item.href}
							aria-current={item.active() ? 'page' : undefined}
							class="block rounded-[var(--ra-radius-md)] px-3 py-2 text-base font-medium {item.active()
								? 'text-torch-bright bg-[color-mix(in_oklab,var(--ra-torch)_14%,transparent)]'
								: 'text-ink-lo hover:text-ink-hi'}"
						>
							{item.name}
						</a>
					{/each}
				</div>
			</div>
		{/if}
	</nav>

	<!-- Main content -->
	<div bind:this={mainContent} class="mx-auto max-w-7xl px-4 pt-24 pb-10 sm:px-6 lg:px-8">
		{@render children()}
	</div>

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
							<a href="/market/guide/" class="text-ink-lo hover:text-torch text-sm">
								Trading Guide
							</a>
						</li>
						<li>
							<a href="/market/faq/" class="text-ink-lo hover:text-torch text-sm">FAQ</a>
						</li>
						<li>
							<a href="/market/rules/" class="text-ink-lo hover:text-torch text-sm">
								Community Rules
							</a>
						</li>
						<li>
							<a href="/market/support/" class="text-ink-lo hover:text-torch text-sm"> Support </a>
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

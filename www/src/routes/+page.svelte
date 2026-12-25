<script lang="ts">
	import { onMount } from 'svelte';
	import { gsap } from 'gsap';
	import { GameCard, Panel, EASE_OUT } from '@rwby/design-core';
	import { getCardArtUri } from '#lib/card.js';
	import SiteHeader from '#lib/site/SiteHeader.svelte';

	// The Go server redirects /invite to the bot's OAuth authorize URL with
	// the running application's id (preprod runs its own Discord app).
	const INVITE_URL = '/invite';

	// Hero cards use card types the CDN really serves (cards/img): one card per
	// tier, Common to Collector, same size on every screen. They render larger
	// than the 128px icon thumbnail (172 CSS px on desktop, 2-3x that in device
	// pixels), so they take the full 512px art like pack reveals do.
	const HERO_CARDS = [
		{
			icon: getCardArtUri('nora'),
			name: 'Nora Valkyrie',
			rarity: 0,
			level: 2,
			iv: 57,
			ev: 0
		},
		{ icon: getCardArtUri('adam'), name: 'Adam Taurus', rarity: 2, level: 13, iv: 90, ev: 0 },
		{ icon: getCardArtUri('ruby'), name: 'Ruby Rose', rarity: 4, level: 12, iv: 92, ev: 0 },
		{
			icon: getCardArtUri('ruby/summer'),
			name: 'Ruby Rose Summer Edition',
			rarity: 5,
			level: 20,
			iv: 99,
			ev: 0
		}
	];

	const FEATURES = [
		{
			title: 'Collect cards',
			body: 'Open boxes and pull your favorite characters, from Common to Collector.',
			icon: 'M6.429 9.75L2.25 12l4.179 2.25m0-4.5l5.571 3 5.571-3m-11.142 0L2.25 7.5 12 2.25l9.75 5.25-4.179 2.25m0 0L21.75 12l-4.179 2.25m0 0l4.179 2.25L12 21.75 2.25 16.5l4.179-2.25m11.142 0l-5.571 3-5.571-3'
		},
		{
			title: 'Crack loot boxes',
			body: 'Every box is a chance at Legendary and Collector pulls.',
			icon: 'M20.25 7.5l-.625 10.632a2.25 2.25 0 01-2.247 2.118H6.622a2.25 2.25 0 01-2.247-2.118L3.75 7.5M10 11.25h4M3.375 7.5h17.25c.621 0 1.125-.504 1.125-1.125v-1.5c0-.621-.504-1.125-1.125-1.125H3.375c-.621 0-1.125.504-1.125 1.125v1.5c0 .621.504 1.125 1.125 1.125z'
		},
		{
			title: 'Trade with players',
			body: 'Swap duplicates with other players to complete your set.',
			icon: 'M7.5 21L3 16.5m0 0L7.5 12M3 16.5h13.5m0-13.5L21 7.5m0 0L16.5 12M21 7.5H7.5'
		},
		{
			title: 'Shop the market',
			body: 'Buy and sell on RWBYzon, or bid in live auctions.',
			icon: 'M2.25 3h1.386c.51 0 .955.343 1.087.835l.383 1.437M7.5 14.25a3 3 0 00-3 3h15.75m-12.75-3h11.218c1.121-2.3 2.1-4.684 2.924-7.138a60.114 60.114 0 00-16.536-1.84M7.5 14.25L5.106 5.272M6 20.25a.75.75 0 11-1.5 0 .75.75 0 011.5 0zm12.75 0a.75.75 0 11-1.5 0 .75.75 0 011.5 0z'
		},
		{
			title: 'Run dungeons',
			body: 'Dive into dungeons, fight the Grimm, and bring the loot home.',
			icon: 'M3.75 21h16.5M4.5 3h15M5.25 3v18m13.5-18v18M9 6.75h1.5m-1.5 3h1.5m-1.5 3h1.5m3-6H15m-1.5 3H15m-1.5 3H15M9 21v-3.375c0-.621.504-1.125 1.125-1.125h3.75c.621 0 1.125.504 1.125 1.125V21'
		}
	];

	onMount(() => {
		// Skip entrance animations when the player prefers reduced motion.
		if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;

		gsap.from('.hero-content', {
			opacity: 0,
			y: -30,
			duration: 0.8,
			ease: EASE_OUT
		});

		gsap.from('.hero-card', {
			opacity: 0,
			y: 40,
			stagger: 0.15,
			duration: 0.7,
			delay: 0.3,
			ease: EASE_OUT
		});

		gsap.from('.feature-card', {
			opacity: 0,
			y: 50,
			stagger: 0.15,
			duration: 0.7,
			delay: 0.5,
			ease: EASE_OUT
		});

		gsap.from('.cta-section', {
			opacity: 0,
			y: 30,
			duration: 0.8,
			delay: 0.9,
			ease: EASE_OUT
		});
	});
</script>

<svelte:head>
	<title>RWBY Adventures · Discord card game</title>
	<meta
		name="description"
		content="Pull your favorite huntsmen, upgrade them at the forge, trade on the market and dive into dungeons. A Discord card game set in Remnant."
	/>
	<link rel="canonical" href="https://rwbyadventures.com/" />
	<meta property="og:title" content="RWBY Adventures · Discord card game" />
	<meta
		property="og:description"
		content="Pull your favorite huntsmen, upgrade them at the forge, trade on the market and dive into dungeons."
	/>
	<meta property="og:url" content="https://rwbyadventures.com/" />
	{@html `<script type="application/ld+json">${JSON.stringify({
		'@context': 'https://schema.org',
		'@type': 'SoftwareApplication',
		name: 'RWBY Adventures',
		applicationCategory: 'GameApplication',
		operatingSystem: 'Discord',
		description:
			'A Discord card game set in Remnant: collect cards, upgrade them at the forge, trade on the market and dive into dungeons.',
		offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
		url: 'https://rwbyadventures.com/'
	})}</script>`}
</svelte:head>

{#snippet ctaButton(href: string, label: string, kind: 'primary' | 'ghost' = 'primary')}
	<a
		{href}
		class="font-display inline-flex items-center justify-center rounded-[var(--ra-radius-md)] border font-semibold tracking-wider uppercase transition duration-150 ease-[var(--ra-ease-out)] select-none hover:brightness-110 active:translate-y-px {kind ===
		'primary'
			? 'border-torch-dim text-canvas-0 bg-[linear-gradient(180deg,var(--ra-torch-bright),var(--ra-torch)_55%,var(--ra-torch-dim))] px-6 py-2.5 text-base'
			: 'border-line bg-surface text-ink px-5 py-2.5 text-sm'}"
	>
		{label}
	</a>
{/snippet}

<div class="ra-backdrop font-body min-h-screen">
	<SiteHeader />

	<main id="main">
		<!-- Hero: name, pitch and a tier ramp of real cards -->
		<section class="w-full px-4 pt-14 pb-16 sm:pt-20">
			<div class="hero-content mx-auto max-w-5xl text-center">
				<h1
					class="font-display text-ink-hi text-5xl font-bold tracking-tight sm:text-6xl md:text-7xl"
				>
					RWBY <span class="text-torch">Adventures</span>
				</h1>
				<p class="text-ink mx-auto mt-6 max-w-2xl text-lg sm:text-xl">
					A Discord card game set in Remnant. Collect your favorite huntsmen, crack boxes, trade
					with other players and dive into dungeons.
				</p>
				<div class="mt-8 flex flex-wrap items-center justify-center gap-4">
					{@render ctaButton(INVITE_URL, 'Add to Discord')}
					{@render ctaButton('/market/listings/', 'Open market', 'ghost')}
					{@render ctaButton('/stats/', 'Stats', 'ghost')}
					{@render ctaButton('/docs/', 'Guide', 'ghost')}
				</div>
				<!-- Two-up on phones and tablets, one bottom-aligned row from lg up:
			     the four md cards plus gaps need 840px, which only fits from
			     there. -->
				<div class="mt-14 grid grid-cols-2 justify-items-center gap-3 lg:hidden">
					{#each HERO_CARDS as card (card.name)}
						<div class="hero-card">
							<GameCard
								icon={card.icon}
								cutout
								name={card.name}
								rarity={card.rarity}
								level={card.level}
								iv={card.iv}
								ev={card.ev}
								size="sm"
							/>
						</div>
					{/each}
				</div>
				<div class="mt-14 hidden items-end justify-center gap-6 lg:flex">
					{#each HERO_CARDS as card (card.name)}
						<div class="hero-card">
							<GameCard
								icon={card.icon}
								cutout
								name={card.name}
								rarity={card.rarity}
								level={card.level}
								iv={card.iv}
								ev={card.ev}
								size="md"
							/>
						</div>
					{/each}
				</div>
			</div>
		</section>

		<!-- Features: what the bot does -->
		<section class="w-full px-4 py-16">
			<div class="mx-auto max-w-6xl">
				<h2 class="font-display text-ink-hi text-center text-3xl font-bold tracking-tight">
					Your adventure, in five moves
				</h2>
				<div class="mt-12 grid gap-6 md:grid-cols-2 lg:grid-cols-3">
					{#each FEATURES as feature (feature.title)}
						<div class="feature-card">
							<Panel variant="stone">
								<div
									class="text-torch mb-4 flex h-11 w-11 items-center justify-center rounded-[var(--ra-radius-md)] bg-[color-mix(in_oklab,var(--ra-torch)_14%,transparent)]"
								>
									<svg
										xmlns="http://www.w3.org/2000/svg"
										fill="none"
										viewBox="0 0 24 24"
										stroke-width="1.5"
										stroke="currentColor"
										class="h-6 w-6"
									>
										<path stroke-linecap="round" stroke-linejoin="round" d={feature.icon} />
									</svg>
								</div>
								<h3 class="font-display text-ink-hi text-lg font-semibold">{feature.title}</h3>
								<p class="text-ink mt-2 text-sm leading-relaxed">{feature.body}</p>
							</Panel>
						</div>
					{/each}
					<!-- The sixth tile is the invitation to the market. -->
					<div class="feature-card">
						<Panel variant="void">
							<h3 class="font-display text-ink-hi text-lg font-semibold">RWBYzon</h3>
							<p class="text-ink mt-2 text-sm leading-relaxed">
								The player-run market, straight from the bot: every listing and auction on the web.
							</p>
							<div class="mt-4">
								{@render ctaButton('/market/', 'Browse RWBYzon')}
							</div>
						</Panel>
					</div>
				</div>
			</div>
		</section>

		<!-- Closing call to action -->
		<section class="cta-section w-full px-4 py-16">
			<div class="mx-auto max-w-3xl text-center">
				<h2 class="font-display text-ink-hi text-3xl font-bold tracking-tight">
					Ready to start your adventure?
				</h2>
				<p class="text-ink mx-auto mt-4 max-w-xl text-lg">
					Add the bot to your server and your first cards are waiting.
				</p>
				<div class="mt-8 flex flex-wrap items-center justify-center gap-4">
					{@render ctaButton(INVITE_URL, 'Add to Discord')}
				</div>
			</div>
		</section>
	</main>

	<footer class="border-line w-full border-t px-4 py-8">
		<p class="text-ink-faint text-center text-sm">
			© {new Date().getFullYear()} RWBY Adventures, made by Yewolf.
			<a href="/stats/" class="text-ink-lo hover:text-torch underline-offset-2 hover:underline">
				Stats
			</a>
			<a
				href="/changelog/"
				class="text-ink-lo hover:text-torch ml-3 underline-offset-2 hover:underline"
			>
				Changelog
			</a>
			<a
				href="https://discord.gg/adJGyVxv7H"
				target="_blank"
				rel="noreferrer"
				class="text-ink-lo hover:text-torch ml-3 underline-offset-2 hover:underline"
			>
				Support server
			</a>
		</p>
	</footer>
</div>

<style>
	/* Panels do not take a class yet (rest-props are a design-system follow-up),
	   so the feature tiles stretch to equal heights through their wrappers. */
	.feature-card {
		height: 100%;
	}

	.feature-card :global(.ra-panel) {
		height: 100%;
	}
</style>

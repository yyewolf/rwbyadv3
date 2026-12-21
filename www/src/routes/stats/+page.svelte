<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { flip } from 'svelte/animate';
	import { gsap } from 'gsap';
	import {
		Button,
		EASE_OUT,
		GameCard,
		Panel,
		RarityBadge,
		Skeleton,
		tierName,
		tierToken
	} from '@rwby/design-core';
	import { formatIv, getCardIconUri } from '#lib/card.js';
	import { createStatsFeed, fetchOlder } from '#lib/stats/client.js';
	import { formatRelative } from '#lib/stats/relativeTime.js';
	import { StatsWall, type StatsShown } from '#lib/stats/queue.js';
	import type { FeedEventKind, FeedMessage, FeedPull } from '#lib/stats/types.js';

	// The Go server redirects /invite to the bot's OAuth authorize URL.
	const INVITE_URL = '/invite';

	// The pure wall holds the state; these runes mirror it for the template.
	const wall = new StatsWall();
	let cards = $state.raw<FeedPull[]>([]);
	let shown = $state<StatsShown | null>(null);
	let pulsing = $state(false);
	let now = $state(Date.now());
	let reducedMotion = $state(false);

	// Older pulls load when the end of the list comes near.
	let complete = $state(false);
	let olderFailed = $state(false);
	let loadingOlder = false;
	let listHead = $state<HTMLElement>();
	let listEnd = $state<HTMLElement>();
	let endObserver: IntersectionObserver | undefined;

	// New pulls that wait while the visitor reads further down.
	let waitingAbove = $state(0);

	let tickTimer: ReturnType<typeof setTimeout> | undefined;
	let pulseTimer: ReturnType<typeof setTimeout> | undefined;

	// The cards that landed live: only those play an entrance. A snapshot or a
	// catch-up just shows its cards, or every rare would flash at once.
	const landed = new Set<string>();

	const count = new Intl.NumberFormat('en-US');

	function refresh() {
		cards = wall.wall;
		shown = wall.shown;
		complete = wall.complete;
		waitingAbove = wall.heldCount;
	}

	// Lands one card (or catches up when the tab is hidden) and books the next.
	// The timer runs even when nothing waits, so a card that arrives right
	// after a Legendary still leaves it its moment.
	function pump() {
		clearTimeout(tickTimer);
		tickTimer = undefined;
		const landing = wall.tick(document.hidden);
		if (!landing) return;

		if (landing.animated) {
			for (const card of landing.cards) landed.add(card.key);
			if (landing.big) {
				pulsing = true;
				clearTimeout(pulseTimer);
				pulseTimer = setTimeout(() => (pulsing = false), 1000);
			}
		}
		refresh();
		tickTimer = setTimeout(pump, landing.delayMs);
	}

	function onEvent(kind: FeedEventKind, message: FeedMessage) {
		if (kind === 'snapshot') landed.clear();
		wall.receive(kind, message, document.hidden);
		refresh();
		if (!tickTimer) pump();
	}

	async function loadOlder() {
		const before = wall.cursor;
		if (loadingOlder || before === null || wall.complete) return;
		loadingOlder = true;
		olderFailed = false;
		const epoch = wall.epoch;
		try {
			wall.append(await fetchOlder(before), epoch);
			refresh();
		} catch {
			olderFailed = true;
		}
		loadingOlder = false;

		// The observer only speaks when the end comes into reach. Watching it
		// anew asks again, for when one page did not push it out.
		await tick();
		if (!olderFailed) watchEnd();
	}

	function watchEnd() {
		endObserver?.disconnect();
		if (listEnd) endObserver?.observe(listEnd);
	}
	$effect(watchEnd);

	// Above the list new pulls land; past its start they wait.
	$effect(() => {
		if (!listHead) return;
		const observer = new IntersectionObserver(([entry]) => {
			if (!entry.isIntersecting && entry.boundingClientRect.top < 0) {
				wall.hold();
				refresh();
			} else {
				wall.release(document.hidden);
				refresh();
				if (!tickTimer) pump();
			}
		});
		observer.observe(listHead);
		return () => observer.disconnect();
	});

	function showNewest() {
		listHead?.scrollIntoView({ behavior: reducedMotion ? 'auto' : 'smooth' });
	}

	onMount(() => {
		const motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)');
		reducedMotion = motionQuery.matches;
		const onMotionChange = (event: MediaQueryListEvent) => (reducedMotion = event.matches);
		motionQuery.addEventListener('change', onMotionChange);

		endObserver = new IntersectionObserver(
			(entries) => {
				if (entries.some((entry) => entry.isIntersecting)) loadOlder();
			},
			{ rootMargin: '800px' }
		);
		watchEnd();

		const clock = setInterval(() => (now = Date.now()), 1000);

		// Hiding the tab throttles timers, so whatever waits lands at once.
		const onVisibility = () => {
			if (document.hidden && wall.waiting > 0) pump();
		};

		const feed = createStatsFeed(onEvent);
		document.addEventListener('visibilitychange', onVisibility);

		// Same quiet settle as the landing page, skipped for reduced motion.
		if (!motionQuery.matches) {
			gsap.from('.stats-intro', { opacity: 0, y: -20, duration: 0.7, ease: EASE_OUT });
		}

		return () => {
			feed.close();
			endObserver?.disconnect();
			clearInterval(clock);
			clearTimeout(tickTimer);
			clearTimeout(pulseTimer);
			motionQuery.removeEventListener('change', onMotionChange);
			document.removeEventListener('visibilitychange', onVisibility);
		};
	});

	const rarityTotal = $derived(shown ? shown.byRarity.reduce((sum, count) => sum + count, 0) : 0);
</script>

<svelte:head>
	<title>Stats · RWBY Adventures</title>
	<meta name="description" content="Recent card pulls and today's numbers." />
	<link rel="canonical" href="https://rwbyadventures.com/stats/" />
	<meta property="og:title" content="Stats · RWBY Adventures" />
	<meta property="og:description" content="Recent card pulls and today's numbers." />
	<meta property="og:url" content="https://rwbyadventures.com/stats/" />
</svelte:head>

{#snippet ghostLink(href: string, label: string)}
	<a
		{href}
		class="border-line bg-surface text-ink font-display inline-flex items-center justify-center rounded-[var(--ra-radius-md)] border px-4 py-2 text-xs font-semibold tracking-wider uppercase transition duration-150 ease-[var(--ra-ease-out)] select-none hover:brightness-110"
	>
		{label}
	</a>
{/snippet}

<main class="ra-backdrop font-body min-h-screen">
	<header class="border-line w-full border-b">
		<div class="mx-auto flex h-14 max-w-6xl items-center justify-between px-4">
			<a
				href="/"
				class="font-display text-torch text-lg font-bold tracking-tight transition hover:brightness-110"
			>
				RWBY Adventures
			</a>
			{@render ghostLink(INVITE_URL, 'Add to Discord')}
		</div>
	</header>

	<div class="mx-auto max-w-6xl px-4 py-10">
		<section class="stats-intro">
			<h1 class="font-display text-ink-hi text-3xl font-bold tracking-tight sm:text-4xl">Stats</h1>

			<div class="mt-8 grid items-end gap-8 lg:grid-cols-2 lg:gap-12">
				<div>
					<p class="font-display text-ink-lo text-xs font-semibold tracking-wider uppercase">
						Cards pulled today
					</p>
					{#if shown}
						<span
							class="text-ink-hi mt-2 inline-block origin-bottom-left font-mono text-7xl leading-none font-bold tabular-nums sm:text-8xl {pulsing
								? 'number-pulse'
								: ''}"
						>
							{#key shown.today}
								<span class="inline-block {landed.size ? 'number-tick' : ''}">
									{count.format(shown.today)}
								</span>
							{/key}
						</span>
					{:else}
						<Skeleton variant="block" class="mt-2 h-18 w-56 sm:h-24" />
					{/if}
				</div>

				<!-- Today's split by rarity: one thin bar in the tier colours, all six named. -->
				<div>
					<h2 class="font-display text-ink-lo text-xs font-semibold tracking-wider uppercase">
						Today by rarity
					</h2>
					{#if shown}
						<div class="border-line bg-canvas-3 mt-4 flex h-2 overflow-hidden rounded-full">
							{#each shown.byRarity as tally, rarity (rarity)}
								<div
									class="rarity-segment"
									style="background: var({tierToken(rarity)}); width: {rarityTotal
										? (tally / rarityTotal) * 100
										: 0}%;"
								></div>
							{/each}
						</div>
						<div class="mt-4 grid grid-cols-2 gap-x-6 gap-y-2 sm:grid-cols-3">
							{#each shown.byRarity as tally, rarity (rarity)}
								<div class="flex items-center gap-2">
									<span
										class="h-2.5 w-2.5 shrink-0 rounded-full"
										style="background: var({tierToken(rarity)})"
										aria-hidden="true"
									></span>
									<span class="text-ink text-sm">{tierName(rarity)}</span>
									<span class="text-ink-hi ml-auto font-mono text-sm tabular-nums">
										{count.format(tally)}
									</span>
								</div>
							{/each}
						</div>
					{:else}
						<Skeleton variant="block" class="mt-4 h-2" />
						<div class="mt-4 grid grid-cols-2 gap-4 sm:grid-cols-3">
							{#each Array.from({ length: 6 }) as _, index (index)}
								<Skeleton variant="text" />
							{/each}
						</div>
					{/if}
				</div>
			</div>
		</section>

		<!-- Three facts, no players attached to them. Above the
		     list: nothing below an endless one can be reached. -->
		<section class="mt-8 grid grid-cols-2 gap-4 md:grid-cols-3">
			<Panel class="col-span-2 md:col-span-1">
				<h2 class="font-display text-ink-lo text-xs font-semibold tracking-wider uppercase">
					Best IV today
				</h2>
				{#if shown === null}
					<Skeleton variant="text" class="mt-4" />
				{:else if shown.bestToday}
					<div class="mt-4 flex items-center gap-3">
						<img
							src={getCardIconUri(shown.bestToday.cardType)}
							alt=""
							class="border-line h-12 w-12 rounded-[var(--ra-radius-md)] border object-cover"
						/>
						<div class="min-w-0">
							<p class="text-ink-hi truncate text-sm font-semibold">{shown.bestToday.name}</p>
							<p class="text-ink-lo font-mono text-sm tabular-nums">
								IV {formatIv(shown.bestToday.iv)}%
							</p>
						</div>
						<span class="ml-auto shrink-0">
							<RarityBadge rarity={shown.bestToday.rarity} grimm={shown.bestToday.grimm} />
						</span>
					</div>
				{:else}
					<p class="text-ink-lo mt-4 text-sm">None yet</p>
				{/if}
			</Panel>

			<Panel>
				<h2 class="font-display text-ink-lo text-xs font-semibold tracking-wider uppercase">
					Last Collector
				</h2>
				{#if shown === null}
					<Skeleton variant="text" class="mt-4" />
				{:else if shown.lastCollector}
					<div class="mt-4 flex items-center gap-3">
						<img
							src={getCardIconUri(shown.lastCollector.cardType)}
							alt=""
							class="border-line h-12 w-12 rounded-[var(--ra-radius-md)] border object-cover"
						/>
						<div class="min-w-0">
							<p class="text-ink-hi truncate text-sm font-semibold">{shown.lastCollector.name}</p>
							<p class="text-ink-lo text-sm">{formatRelative(shown.lastCollector.at, now)}</p>
						</div>
					</div>
				{:else}
					<p class="text-ink-lo mt-4 text-sm">None yet</p>
				{/if}
			</Panel>

			<Panel>
				<h2 class="font-display text-ink-lo text-xs font-semibold tracking-wider uppercase">
					Pulled this week
				</h2>
				{#if shown === null}
					<Skeleton variant="text" class="mt-4" />
				{:else}
					<div class="mt-4">
						<p class="text-ink-hi font-mono text-3xl leading-none font-bold tabular-nums">
							{count.format(shown.week)}
						</p>
					</div>
				{/if}
			</Panel>
		</section>

		<section class="mt-12">
			<h2
				bind:this={listHead}
				class="font-display text-ink-hi scroll-mt-6 text-xl font-bold tracking-tight"
			>
				Recent pulls
			</h2>
			{#if shown === null}
				<div
					class="mt-6 grid grid-cols-[repeat(2,auto)] justify-around gap-y-4 sm:grid-cols-[repeat(3,auto)] sm:justify-between md:grid-cols-[repeat(4,auto)] lg:grid-cols-[repeat(6,auto)]"
				>
					{#each Array.from({ length: 6 }) as _, index (index)}
						<Skeleton variant="card" class="w-36" />
					{/each}
				</div>
			{:else if cards.length === 0}
				<p class="text-ink-lo mt-6">No pulls yet.</p>
			{:else}
				<ol
					class="mt-6 grid list-none grid-cols-[repeat(2,auto)] justify-around gap-y-4 sm:grid-cols-[repeat(3,auto)] sm:justify-between md:grid-cols-[repeat(4,auto)] lg:grid-cols-[repeat(6,auto)]"
				>
					{#each cards as pull (pull.key)}
						<!-- flip stays on the li with an explicit duration; the entrance
						     animates the inner element, so the two never fight. -->
						<li animate:flip={{ duration: reducedMotion ? 0 : 350 }}>
							<div
								class={landed.has(pull.key) ? (pull.rarity >= 4 ? 'land land-big' : 'land') : ''}
								style="--tier: var({tierToken(pull.rarity, pull.grimm)})"
							>
								<GameCard
									icon={getCardIconUri(pull.cardType)}
									cutout
									name={pull.name}
									rarity={pull.rarity}
									grimm={pull.grimm}
									iv={pull.iv}
									size="sm"
								>
									{#snippet footer()}
										<time datetime={pull.at} class="text-ink-lo text-xs">
											{formatRelative(pull.at, now)}
										</time>
									{/snippet}
								</GameCard>
							</div>
						</li>
					{/each}
				</ol>
				<div bind:this={listEnd} class="text-ink-lo mt-8 flex justify-center text-sm">
					{#if complete}
						<p>No older pulls.</p>
					{:else if olderFailed}
						<Button variant="ghost" size="sm" onclick={loadOlder}>Load more</Button>
					{:else}
						<p>Loading older pulls</p>
					{/if}
				</div>
			{/if}
		</section>
	</div>

	{#if waitingAbove > 0}
		<div class="fixed inset-x-0 top-4 z-10 flex justify-center">
			<Button size="sm" onclick={showNewest}>
				{count.format(waitingAbove)} new {waitingAbove === 1 ? 'pull' : 'pulls'}
			</Button>
		</div>
	{/if}
</main>

<style>
	/* A Legendary or Collector holds the stage: the ring breathes once in the
	   tier colour while the card settles. Transform and opacity only. */
	.land {
		position: relative;
	}
	.land::after {
		content: '';
		position: absolute;
		inset: -6px;
		border-radius: calc(var(--ra-radius-lg) + 6px);
		opacity: 0;
		pointer-events: none;
	}
	.land-big::after {
		box-shadow:
			0 0 0 2px var(--tier),
			0 0 26px 8px color-mix(in oklab, var(--tier) 50%, transparent);
	}

	@media (prefers-reduced-motion: no-preference) {
		.rarity-segment {
			transition: width 700ms var(--ra-ease-out);
		}
		.land {
			animation: land-quiet 380ms var(--ra-ease-out);
		}
		.land-big {
			animation: land-big 900ms var(--ra-ease-out);
		}
		.land-big::after {
			animation: ring-flash 1100ms var(--ra-ease-out);
		}
		.number-tick {
			animation: number-tick 260ms var(--ra-ease-out);
		}
		.number-pulse {
			animation: number-pulse 900ms var(--ra-ease-out);
		}
	}

	@keyframes land-quiet {
		0% {
			opacity: 0;
			transform: translateY(-16px) scale(0.92);
		}
		65% {
			opacity: 1;
			transform: translateY(3px) scale(1.03);
		}
		100% {
			opacity: 1;
			transform: translateY(0) scale(1);
		}
	}
	@keyframes land-big {
		0% {
			opacity: 0;
			transform: scale(1.35);
		}
		55% {
			opacity: 1;
			transform: scale(0.96);
		}
		100% {
			opacity: 1;
			transform: scale(1);
		}
	}
	@keyframes ring-flash {
		0% {
			opacity: 0;
		}
		30% {
			opacity: 1;
		}
		100% {
			opacity: 0;
		}
	}
	@keyframes number-tick {
		0% {
			opacity: 0.5;
			transform: translateY(10%);
		}
		100% {
			opacity: 1;
			transform: translateY(0);
		}
	}
	@keyframes number-pulse {
		0% {
			transform: scale(1);
		}
		40% {
			transform: scale(1.06);
		}
		100% {
			transform: scale(1);
		}
	}
</style>

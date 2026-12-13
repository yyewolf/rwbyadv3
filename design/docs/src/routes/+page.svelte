<script lang="ts">
	import { GameCard, Panel, RarityBadge } from '@rwby/design-core';
	import { ART } from '../lib/demo';

	const TEAM = [
		{ icon: ART.weiss, name: 'Weiss Schnee', rarity: 3, level: 38, iv: 91, tilt: -7, lift: 20 },
		{ icon: ART.ruby, name: 'Ruby Rose', rarity: 5, level: 42, iv: 98, tilt: -2, lift: 0 },
		{ icon: ART.yang, name: 'Yang Xiao Long', rarity: 4, level: 40, iv: 95, tilt: 3, lift: 6 },
		{ icon: ART.blake, name: 'Blake Belladonna', rarity: 2, level: 36, iv: 88, tilt: 8, lift: 24 }
	];

	const SECTIONS = [
		{
			href: '/foundations/color',
			title: 'Color',
			body: 'The bot’s embed colors, byte for byte, plus the dungeon canvas and torchlight.'
		},
		{
			href: '/foundations/type',
			title: 'Type',
			body: 'Chakra Petch for the HUD, Sora for reading, JetBrains Mono for stats and Lien.'
		},
		{
			href: '/foundations/motion',
			title: 'Motion',
			body: 'Snappy by default. The spring is saved for legendary pulls.'
		},
		{
			href: '/components',
			title: 'Components',
			body: 'Cards, panels, HUD pieces and forms, each with live controls.'
		},
		{
			href: '/patterns',
			title: 'Patterns',
			body: 'A market listing, a dungeon HUD and a profile, composed from the kit.'
		},
		{
			href: '/kitchen-sink',
			title: 'Kitchen sink',
			body: 'Every component on one page, to catch regressions by eye.'
		}
	];
</script>

<svelte:head>
	<title>RWBY Adventures — Design System</title>
	<meta name="description" content="Tokens, components and patterns for RWBY Adventures on the web" />
</svelte:head>

<section class="grid items-center gap-12 lg:grid-cols-[minmax(0,1fr)_auto]">
	<div>
		<p class="font-display text-xs font-semibold uppercase tracking-widest text-[var(--ra-torch)]">
			RWBY Adventures on the web
		</p>
		<h1 class="mt-3 font-display text-5xl font-bold leading-[1.05] tracking-tight text-[var(--ra-ink-hi)]">
			The web should feel like the next turn of the game.
		</h1>
		<p class="mt-5 max-w-lg text-base leading-relaxed text-[var(--ra-ink-lo)]">
			The bot’s rarity colors, its purple dungeon canvas and the
			<span class="font-mono text-[var(--ra-torch)]">Ⱡ</span> of Lien, in one token file that plain
			CSS and Tailwind both read, with Svelte components built on top.
		</p>
		<div class="mt-6 flex flex-wrap items-center gap-2">
			{#each [0, 1, 2, 3, 4, 5] as r (r)}
				<RarityBadge rarity={r} />
			{/each}
		</div>
	</div>

	<div class="relative flex h-72 items-end justify-center" aria-label="Team RWBY">
		{#each TEAM as { tilt, lift, ...card }, i (card.name)}
			<div
				class="-mx-3"
				style="transform: translateY({lift}px) rotate({tilt}deg); z-index: {i === 1 ? 10 : i};"
			>
				<GameCard {...card} size="sm" />
			</div>
		{/each}
	</div>
</section>

<section class="mt-20 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
	{#each SECTIONS as s (s.href)}
		<a href={s.href} class="group block rounded-[var(--ra-radius-lg)] focus-visible:outline-offset-4">
			<Panel>
				{#snippet header()}
					<span class="flex items-center justify-between text-[var(--ra-ink-hi)]">
						{s.title}
						<span
							class="text-[var(--ra-torch)] transition-transform duration-150 group-hover:translate-x-1"
							aria-hidden="true">→</span
						>
					</span>
				{/snippet}
				<p class="text-sm leading-relaxed text-[var(--ra-ink-lo)]">{s.body}</p>
			</Panel>
		</a>
	{/each}
</section>

<script lang="ts">
	// Dev-only: the card art in the places it shows, without a bot, a server
	// or Discord. Renders nothing in a production build. Card art is one
	// transparent cutout per card; GameCard (cutout) and img.ra-cutout paint
	// the tier light behind it.
	//
	// ?scene=cards   GameCards across every tier, characters, variants, Grimm
	// ?scene=reveal  a box open's card reveal
	// ?scene=batch   a bulk open's grid
	// ?scene=collection  the backpack, its tiles and a card's panel
	// ?scene=missions    expeditions with cards out
	// No scene shows cards, reveal and batch on one page.
	import { GameCard } from '@rwby/design-core';
	import Reveal from '../../../lib/boxes/Reveal.svelte';
	import Batch from '../../../lib/boxes/Batch.svelte';
	import Collection from '../../../lib/collection/Collection.svelte';
	import Missions from '../../../lib/missions/Missions.svelte';
	import type { OpenedCard } from '../../../lib/boxes/types';
	import type { OwnedCard } from '../../../lib/activity/api';
	import { getCardIconUri } from '../../../lib/card';

	const dev = import.meta.env.DEV;
	const scene = dev ? (new URLSearchParams(location.search).get('scene') ?? '') : '';
	const show = (want: string) =>
		dev && (scene === want || (scene === '' && ['cards', 'reveal', 'batch'].includes(want)));

	// One of each kind of source: windowed screenshots, fan art, owner
	// supplied pictures, event editions from v2, chibi editions and Grimm.
	const SAMPLE: [string, string, boolean?][] = [
		['ruby', 'Ruby Rose'],
		['weiss-schnee', 'Weiss Schnee'],
		['blake-belladonna', 'Blake Belladonna'],
		['yang-xiao-long', 'Yang Xiao Long'],
		['hazel-rainart', 'Hazel Rainart'],
		['velvet-scarlatina', 'Velvet Scarlatina'],
		['sage-ayana', 'Sage Ayana'],
		['zwei', 'Zwei'],
		['ruby/summer', 'Ruby Rose Summer Edition'],
		['ciel-soleil/easter', 'Ciel Soleil Easter Edition'],
		['jaune-arc/summer', 'Jaune Arc Summer Edition'],
		['pyrrha-nikos/halloween', 'Pyrrha Nikos Halloween Edition'],
		['nevermore', 'Nevermore', true],
		['beowolf', 'Beowolf', true]
	];

	const opened = (i: number): OpenedCard => ({
		id: `c${i}`,
		cardType: SAMPLE[i % SAMPLE.length][0],
		name: SAMPLE[i % SAMPLE.length][1],
		rarity: i % 6,
		iv: 40 + ((i * 7) % 60)
	});

	const owned = (i: number): OwnedCard => {
		const [cardType, name, grimm] = SAMPLE[i % SAMPLE.length];
		return {
			id: `o${i}`,
			number: i + 1,
			cardType,
			name,
			rarity: i % 6,
			level: 10 + i,
			xp: 120,
			xpNext: 400,
			iv: 50 + i,
			ev: i * 3,
			buffs: 0,
			grimm: !!grimm,
			favorite: i === 2,
			categories: ['Preview'],
			stats: { health: 412, aura: 100, armor: 50, damage: 88, healing: 10, speed: 60 }
		};
	};

	if (dev && (scene === 'collection' || scene === 'missions')) {
		const cards = SAMPLE.map((_, i) => owned(i));
		const realFetch = window.fetch;
		const json = (body: unknown) =>
			new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
		window.fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
			const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
			if (url.startsWith('/apis/activity/cards')) return json({ selectedId: 'o0', cards });
			if (url.startsWith('/apis/activity/missions')) {
				const in1h = Math.floor(Date.now() / 1000) + 3600;
				return json({
					expeditions: [
						{ kind: 'mission', title: 'Clear the docks', card: cards[1], endsAt: in1h },
						{ kind: 'hunt', title: 'Thin the pack', card: cards[12], endsAt: in1h }
					],
					kinds: [
						{ kind: 'mission', label: 'Mission', takes: 'characters', seconds: 3600, busy: true },
						{ kind: 'hunt', label: 'Hunt', takes: 'grimm', seconds: 3600, busy: true }
					]
				});
			}
			return realFetch(input, init);
		};
	}

	const noop = () => {};
</script>

<svelte:head><title>Card art preview</title></svelte:head>

{#if dev}
	<main class="sheet">
		{#if show('cards')}
			<h1 class="font-display">Card art</h1>
			<div class="grid">
				{#each SAMPLE as [id, name, grimm], i (id)}
					<GameCard icon={getCardIconUri(id)} {name} rarity={i % 6} grimm={!!grimm} cutout />
				{/each}
			</div>
		{/if}
		{#if show('reveal')}
			<h2 class="font-display">Box reveal</h2>
			<div class="stage">
				<Reveal
					card={opened(4)}
					boxToken="var(--ra-rarity-legendary)"
					canNext={false}
					opening={false}
					onNext={noop}
					onBack={noop}
				/>
			</div>
		{/if}
		{#if show('batch')}
			<h2 class="font-display">Bulk open</h2>
			<div class="stage">
				<Batch
					opened={{
						cards: Array.from({ length: 10 }, (_, i) => opened(i)),
						left: 0,
						newBadges: []
					}}
					onBack={noop}
				/>
			</div>
		{/if}
		{#if show('collection')}
			<div class="stage tall"><Collection onLeave={noop} /></div>
		{/if}
		{#if show('missions')}
			<div class="stage tall"><Missions onLeave={noop} /></div>
		{/if}
	</main>
{/if}

<style>
	.sheet {
		min-height: 100vh;
		padding: 2rem clamp(1rem, 4vw, 3rem) 4rem;
		background: var(--ra-canvas-0);
		color: var(--ra-ink);
	}
	h1,
	h2 {
		color: var(--ra-ink-hi);
		font-size: 1.5rem;
		margin: 1.5rem 0 1rem;
	}
	.grid {
		display: grid;
		gap: 1rem;
		grid-template-columns: repeat(auto-fill, minmax(11rem, 1fr));
	}
	.stage {
		position: relative;
		height: 34rem;
		overflow: hidden;
		border: 1px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
	}
	.stage.tall {
		height: 100vh;
	}
</style>

<script lang="ts">
	import {
		Button,
		CardReveal,
		GameCard,
		LienAmount,
		Panel,
		ProgressBar,
		RarityBadge,
		StatBlock,
		TileGrid,
		Toaster,
		toasts
	} from '@rwby/design-core';
	import { ART, FOREVER_FALL } from '../../lib/demo';

	const LABEL_CLASS =
		'font-display text-[10px] font-semibold uppercase tracking-wider text-[var(--ra-ink-lo)]';


	// A pack of five, dealt face down. The pull order puts the best card last.
	const PACK = [
		{ icon: ART.jaune, name: 'Jaune Arc', rarity: 0, level: 3, iv: 41 },
		{ icon: ART.penny, name: 'Penny Polendina', rarity: 1, level: 5, iv: 63 },
		{ icon: ART.nevermore, name: 'Nevermore', rarity: 2, grimm: true, level: 8, iv: 70 },
		{ icon: ART.pyrrha, name: 'Pyrrha Nikos', rarity: 3, level: 6, iv: 84 },
		{ icon: ART.qrow, name: 'Qrow Branwen', rarity: 4, level: 9, iv: 96 }
	];
	let packOpen = $state(PACK.map(() => false));
	let packDone = $derived(packOpen.every(Boolean));

	function revealAll(): void {
		PACK.forEach((_, i) => setTimeout(() => (packOpen[i] = true), i * 180));
	}

	function resetPack(): void {
		packOpen = PACK.map(() => false);
	}

	let lienBalance = $state(48250);
	const LISTING_PRICE = 12500;

	function buyListing(): void {
		if (lienBalance < LISTING_PRICE) {
			toasts.add({
				title: 'Not enough Lien',
				body: `You need ${LISTING_PRICE - lienBalance} Ⱡ more`,
				flavor: 'danger'
			});
			return;
		}
		lienBalance -= LISTING_PRICE;
		toasts.add({
			title: 'Listing purchased',
			body: `Paid ${LISTING_PRICE} Ⱡ`,
			flavor: 'success'
		});
	}

	function abandonRun(): void {
		toasts.add({
			title: 'Run abandoned',
			body: 'Escaped with your Aura intact',
			flavor: 'danger'
		});
	}
</script>

<svelte:head>
	<title>Patterns — RWBY Design System</title>
	<meta
		name="description"
		content="Three composed UI patterns built entirely from @rwby/design-core components: a market listing, a dungeon HUD and a profile panel."
	/>
</svelte:head>

{#snippet head(title: string, note: string)}
	<h2
		class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
	>
		{title}
	</h2>
	<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">{note}</p>
{/snippet}

<h1
	class="font-display text-4xl font-bold tracking-tight text-[var(--ra-ink-hi)]"
>
	Patterns
</h1>
<p class="mt-2 max-w-2xl text-sm text-[var(--ra-ink-lo)]">
	Four composed examples assembling the kit's components into real UI — a
	market listing, a dungeon HUD, a profile panel and a pack opening. Every color resolves from
	a <code class="font-mono text-xs">--ra-*</code> token; nothing is hardcoded.
</p>

<section class="mt-12">
	<Panel variant="void">
		{#snippet header()}
			<div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
				<h2
					class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
				>
					Vale Exchange
				</h2>
				<RarityBadge rarity={4} />
			</div>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Market listing — GameCard showcase, price and purchase action, wired to
				the toast store.
			</p>
		{/snippet}
		<div class="flex flex-wrap items-start gap-6">
			<GameCard
				icon={ART.ruby}
				name="Ruby Rose"
				rarity={4}
				level={42}
				iv={98}
			/>
			<div class="min-w-52 flex-1">
				<p class="font-display text-xl font-semibold text-[var(--ra-ink-hi)]">
					Level 42 Ruby Rose
				</p>
				<p class="mt-1 text-xs text-[var(--ra-ink-lo)]">
					Seller: <span class="font-mono">petal_bay</span> · Beacon trade floor
				</p>
				<div class="mt-3">
					<p class={LABEL_CLASS}>Asking price</p>
					<div class="mt-1">
						<LienAmount amount={LISTING_PRICE} size="lg" />
					</div>
				</div>
				<div class="mt-3 flex items-center gap-3">
					<Button onclick={buyListing}>Purchase</Button>
					<div>
						<p class={LABEL_CLASS}>Balance</p>
						<div class="mt-0.5">
							<LienAmount amount={lienBalance} />
						</div>
					</div>
				</div>
			</div>
		</div>
	</Panel>
</section>

<section class="mt-12">
	{@render head('Dungeon HUD', 'ProgressBar, StatBlocks, TileGrid and an action Button composed on a stone Panel.')}
	<Panel variant="stone">
		<div class="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
			<div class="flex flex-wrap items-center gap-6">
				<StatBlock label="Floor" value={3} icon="◆" />
				<StatBlock label="Grimm slain" value={7} />
			</div>
			<Button variant="danger" size="sm" onclick={abandonRun}>Abandon run</Button>
		</div>
		<div class="mt-4 max-w-md">
			<p class={LABEL_CLASS}>Aura</p>
			<div class="mt-1.5">
				<ProgressBar value={62} max={100} variant="health" />
			</div>
		</div>
		<div class="mt-5 w-full max-w-md">
			<p class={LABEL_CLASS}>Forever Fall — floor 3</p>
			<div class="mt-2">
				<TileGrid {...FOREVER_FALL} />
			</div>
		</div>
	</Panel>
</section>

<section class="mt-12">
	{@render head('Profile panel', 'A rarity-lit Panel with RarityBadge and StatBlocks — the header carries the tier.')}
	<Panel variant="stone" rarity={5}>
		{#snippet header()}
			<div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
				<h2
					class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
				>
					Yang Xiao Long
				</h2>
				<RarityBadge rarity={5} />
			</div>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Player profile — Panel lit collector.
			</p>
		{/snippet}
		<div class="flex flex-wrap items-center gap-6">
			<StatBlock label="Level" value={47} icon="◆" />
			<StatBlock label="Team" value="RWBY" />
			<StatBlock label="Wins" value={213} />
		</div>
	</Panel>
</section>

<section class="mt-12">
	{@render head('Pack opening', 'CardReveal: five cards dealt face down. Each flips on the spring ease and flares in its tier color — the one place the kit lets motion overshoot.')}
	<Panel variant="void">
		<div class="flex flex-wrap items-end justify-center gap-4 py-4">
			{#each PACK as card, i (card.name)}
				<CardReveal {...card} size="sm" bind:revealed={packOpen[i]} />
			{/each}
		</div>
		<div class="mt-4 flex justify-center gap-3">
			{#if packDone}
				<Button variant="ghost" onclick={resetPack}>Deal again</Button>
			{:else}
				<Button onclick={revealAll}>Reveal all</Button>
			{/if}
		</div>
	</Panel>
</section>

<Toaster />

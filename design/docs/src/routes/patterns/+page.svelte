<script lang="ts">
	import {
		Button,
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

	const LABEL_CLASS =
		'font-display text-[10px] font-semibold uppercase tracking-wider text-[var(--ra-ink-lo)]';

	// A fixed dungeon motif: mostly revealed cells with unexplored gaps.
	const DUNGEON_TILES: (string | null)[] = Array.from({ length: 21 }, (_, i) =>
		i % 7 === 3 || i % 10 === 5 ? null : '/favicon.svg'
	);

	let lienBalance = $state(48250);
	const LISTING_PRICE = 12500;

	function buyListing(): void {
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
		class="font-display text-lg font-bold uppercase tracking-widest text-[var(--ra-ink-hi)]"
	>
		{title}
	</h2>
	<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">{note}</p>
{/snippet}

<h1
	class="font-display text-2xl font-bold uppercase tracking-wide text-[var(--ra-ink-hi)]"
>
	Patterns
</h1>
<p class="mt-2 max-w-2xl text-sm text-[var(--ra-ink-lo)]">
	Three composed examples assembling the kit's components into real UI — a
	market listing, a dungeon HUD and a profile panel. Every color resolves from
	a <code class="font-mono text-xs">--ra-*</code> token; nothing is hardcoded.
</p>

<section class="mt-12">
	<Panel variant="void">
		{#snippet header()}
			<div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
				<h2
					class="font-display text-lg font-bold uppercase tracking-widest text-[var(--ra-ink-hi)]"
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
				icon="/favicon.svg"
				name="Rose Petal"
				rarity={4}
				level={42}
				iv={98}
				size="sm"
			/>
			<div class="min-w-52 flex-1">
				<p class="font-display text-base font-semibold text-[var(--ra-ink-hi)]">
					Rose Petal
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
				<TileGrid cols={7} rows={3} tiles={DUNGEON_TILES} />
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
					class="font-display text-lg font-bold uppercase tracking-widest text-[var(--ra-ink-hi)]"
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

<Toaster />

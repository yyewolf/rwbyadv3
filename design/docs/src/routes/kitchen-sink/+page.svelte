<script lang="ts">
	import {
		Button,
		GameCard,
		Input,
		LienAmount,
		Modal,
		Panel,
		ProgressBar,
		RarityBadge,
		Skeleton,
		StatBlock,
		Tabs,
		TileGrid,
		Toaster,
		toasts
	} from '@rwby/design-core';

	const LABEL_CLASS =
		'font-display text-[10px] font-semibold uppercase tracking-wider text-[var(--ra-ink-lo)]';

	const SECTION_TABS = [
		{ id: 'loadout', label: 'Loadout' },
		{ id: 'quests', label: 'Quests' },
		{ id: 'market', label: 'Market' }
	];

	// A fixed dungeon motif: mostly revealed cells with unexplored gaps.
	const DUNGEON_TILES: (string | null)[] = Array.from({ length: 28 }, (_, i) =>
		i % 7 === 3 || i % 11 === 5 ? null : '/favicon.svg'
	);

	let activeTab = $state('loadout');

	let transferInput = $state('12500');
	let transferAmount = $derived(Number(transferInput) || 0);

	let alertOpen = $state(false);

	function sendLien(): void {
		toasts.add({
			title: 'Lien sent',
			body: `Transferred ${transferAmount} Ⱡ`,
			flavor: 'success'
		});
	}
</script>

<svelte:head>
	<title>Kitchen Sink — RWBY Design System</title>
	<meta
		name="description"
		content="A fake player profile composing every @rwby/design-core component on one page."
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
	Kitchen Sink
</h1>
<p class="mt-2 max-w-2xl text-sm text-[var(--ra-ink-lo)]">
	A fake player profile composing every component at least once — the
	eyeball-regression page. Every color on this page resolves from a
	<code class="font-mono text-xs">--ra-*</code> token; nothing is hardcoded.
</p>

<section class="mt-12">
	<Panel variant="stone" rarity={4}>
		{#snippet header()}
			<div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
				<h2
					class="font-display text-lg font-bold uppercase tracking-widest text-[var(--ra-ink-hi)]"
				>
					Ruby Rose
				</h2>
				<RarityBadge rarity={4} />
			</div>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Player profile — Beacon first-year, team RWBY. Panel lit legendary.
			</p>
		{/snippet}
		<div class="flex flex-wrap items-center gap-6">
			<StatBlock label="Level" value={42} icon="◆" />
			<StatBlock label="Team" value="RWBY" />
			<StatBlock label="Rank" value="First-Year" />
		</div>
		<div class="mt-5 max-w-md">
			<p class={LABEL_CLASS}>Aura</p>
			<div class="mt-1.5">
				<ProgressBar value={62} max={100} variant="health" />
			</div>
		</div>
	</Panel>
</section>

<section class="mt-12">
	{@render head('Party', 'Four GameCards — legendary auto-holo, a forced-holo rare, a Grimm rare, and an uncommon.')}
	<div class="mt-4 flex flex-wrap items-start gap-5">
		<GameCard icon="/favicon.svg" name="Rose Petal" rarity={4} level={42} iv={98} size="sm" />
		<GameCard icon="/favicon.svg" name="Schnee Glyph" rarity={2} holo level={35} iv={97} size="sm" />
		<GameCard icon="/favicon.svg" name="Beowolf Alpha" rarity={3} grimm level={50} iv={88} size="sm" />
		<GameCard icon="/favicon.svg" name="Ember Celica" rarity={1} level={28} iv={81} size="sm" />
	</div>
</section>

<section class="mt-12">
	{@render head('Loadout', 'Tabs bound through the value prop; content swaps per selection.')}
	<div class="mt-4">
		<Tabs items={SECTION_TABS} bind:value={activeTab} />
		<div class="mt-3 text-sm text-[var(--ra-ink-lo)]">
			{#if activeTab === 'loadout'}
				<p>Crescent Rose — high-velocity sniper-scythe. Ammo full, maintenance overdue.</p>
			{:else if activeTab === 'quests'}
				<p>3 active quests · Beacon perimeter sweep at 62%.</p>
			{:else}
				<p>Fromage delivery in two hours — lien balance in the transfer desk below.</p>
			{/if}
		</div>
	</div>
</section>

<section class="mt-12">
	<Panel variant="void">
		{#snippet header()}
			<h2
				class="font-display text-lg font-bold uppercase tracking-widest text-[var(--ra-ink-hi)]"
			>
				Transfer desk
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Input, LienAmount and Buttons on one row — sending posts to the toast
				store.
			</p>
		{/snippet}
		<div class="flex flex-wrap items-end gap-4">
			<div class="w-56">
				<Input label="Transfer amount" type="number" bind:value={transferInput} />
			</div>
			<LienAmount amount={transferAmount} size="lg" />
			<Button onclick={sendLien}>Send</Button>
			<Button variant="ghost" onclick={() => (transferInput = '')}>Clear</Button>
		</div>
	</Panel>
</section>

<section class="mt-12">
	{@render head('Dungeon — Emerald Forest', 'TileGrid at 7×4; darker cells are unexplored.')}
	<div class="mt-4 w-full max-w-md">
		<TileGrid cols={7} rows={4} tiles={DUNGEON_TILES} />
	</div>
</section>

<section class="mt-12">
	{@render head('Quest feed', 'Skeleton placeholders while the feed and next reward load.')}
	<div class="mt-4 grid w-full max-w-2xl gap-6 sm:grid-cols-2">
		<div>
			<p class={LABEL_CLASS}>Incoming reports</p>
			<div class="mt-2">
				<Skeleton variant="text" />
			</div>
		</div>
		<div>
			<p class={LABEL_CLASS}>Next reward</p>
			<div class="mt-2">
				<Skeleton variant="block" />
			</div>
		</div>
	</div>
</section>

<section class="mt-12">
	{@render head('Alerts', 'A Modal trigger and a toast — the page keeps a live Toaster mounted.')}
	<div class="mt-4 flex flex-wrap items-center gap-3">
		<Button variant="danger" onclick={() => (alertOpen = true)}>Open beacon alert</Button>
		<Button
			variant="ghost"
			onclick={() => toasts.add({ title: 'Recon ping', body: 'Nothing on the radar', flavor: 'info' })}
		>
			Ping radar
		</Button>
	</div>
	<Modal open={alertOpen} title="Beacon alert" rarity={5} onclose={() => (alertOpen = false)}>
		<p class="text-sm text-[var(--ra-ink-lo)]">
			A Grimm incursion has been detected near the western gate. Dispatch a
			team?
		</p>
		<div class="mt-4 flex justify-end gap-2">
			<Button variant="ghost" onclick={() => (alertOpen = false)}>Stand down</Button>
			<Button
				variant="danger"
				onclick={() => {
					alertOpen = false;
					toasts.add({ title: 'Dispatch sent', body: 'Team RWBY en route', flavor: 'danger' });
				}}
			>
				Dispatch
			</Button>
		</div>
	</Modal>
</section>

<Toaster />

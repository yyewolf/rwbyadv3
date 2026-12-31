<script lang="ts">
	import {
		Button,
		CardFan,
		CHAR_TIERS,
		GameCard,
		Input,
		LienAmount,
		Modal,
		NavBar,
		Panel,
		ProgressBar,
		RarityBadge,
		Select,
		Skeleton,
		StatBlock,
		Tabs,
		TileGrid,
		Toaster,
		TopNav,
		toasts,
		tierName
	} from '@rwby/design-core';
	import { GRIMM_TIER_ART, TIER_ART, FOREVER_FALL } from '../../lib/demo';

	const LABEL_CLASS =
		'font-display text-[10px] font-semibold uppercase tracking-wider text-[var(--ra-ink-lo)]';
	const FIELD_CLASS =
		'rounded-[var(--ra-radius-sm)] border border-[var(--ra-line)] bg-[var(--ra-surface)] px-2.5 py-1.5 font-body text-xs text-[var(--ra-ink)] transition-colors duration-150 focus:border-[var(--ra-torch)] focus:outline-none';
	const CHECK_CLASS = 'accent-[var(--ra-torch)]';
	const RANGE_CLASS = 'w-44 accent-[var(--ra-torch)]';

	// Button
	let buttonVariant = $state<'primary' | 'ghost' | 'danger'>('primary');
	let buttonRarity = $state('');
	let buttonRarityValue = $derived(
		buttonRarity === '' ? undefined : Number(buttonRarity)
	);
	let buttonSize = $state<'sm' | 'md' | 'lg'>('md');
	let buttonClicks = $state(0);

	// RarityBadge
	let badgeRarity = $state(2);
	let badgeGrimm = $state(false);

	// Panel
	let panelVariant = $state<'stone' | 'void' | 'parchment'>('stone');
	let panelRarity = $state('');
	let panelRarityValue = $derived(
		panelRarity === '' ? undefined : Number(panelRarity)
	);

	// GameCard
	let cardRarity = $state(2);
	let cardGrimm = $state(false);
	let cardHolo = $state(false);
	let cardIv = $state(96);
	let cardLevel = $state(42);
	let cardSize = $state<'sm' | 'md' | 'lg'>('md');

	// CardFan
	let fanTilt = $state(6);
	let fanDrop = $state(6);
	let fanOverlap = $state(12);
	const FAN_TIERS = [0, 2, 4, 5];

	// StatBlock
	let statLabel = $state('Aura');
	let statValue = $state('412');

	// ProgressBar
	let barValue = $state(62);
	let barVariant = $state<'health' | 'lien' | 'xp'>('health');

	// LienAmount
	let lienAmount = $state(12500);
	let lienSize = $state<'sm' | 'md' | 'lg'>('md');

	// Modal
	let modalOpen = $state(false);

	// Tabs
	const TAB_ITEMS = [
		{ id: 'ruby', label: 'Ruby' },
		{ id: 'weiss', label: 'Weiss' },
		{ id: 'blake', label: 'Blake' },
		{ id: 'yang', label: 'Yang' }
	];
	let activeTab = $state('ruby');

	// TopNav and NavBar. Demo links point under /demo/ and the click handler
	// below plays the router, so following one stays on this page.
	const NAV_ITEMS = [
		{ label: 'Market', href: '/demo/market/' },
		{ label: 'Stats', href: '/demo/stats/' },
		{ label: 'Guide', href: '/demo/guide/' },
		{ label: 'Changelog', href: '/demo/changelog/' },
		{ label: 'Support', href: 'https://discord.gg/HTQE4zuj2J', external: true }
	];
	const SECTION_ITEMS = [
		{ label: 'Home', href: '/demo/market/' },
		{ label: 'Listings', href: '/demo/market/listings/' },
		{ label: 'Auctions', href: '/demo/market/auctions/' },
		{ label: 'My trades', href: '/demo/market/trades/' },
		{ label: 'Watchlist', href: '/demo/market/watch/' },
		{ label: 'History', href: '/demo/market/history/' }
	];
	let navPath = $state('/demo/market/listings/');
	let navCollapse = $state<'md' | 'lg'>('md');
	let navBadge = $state(true);
	let navOpen = $state(false);
	let navOrientation = $state<'horizontal' | 'vertical'>('horizontal');
	function demoRoute(event: MouseEvent): void {
		const link = (event.target as Element).closest('a');
		const href = link?.getAttribute('href');
		if (!href?.startsWith('/demo/')) return;
		event.preventDefault();
		navPath = href;
	}
	let sectionItems = $derived(
		navBadge
			? SECTION_ITEMS.map((item) =>
					item.label === 'My trades' ? { ...item, badge: 3 } : item
				)
			: SECTION_ITEMS
	);

	// Input
	let inputValue = $state('');
	let inputError = $state(false);

	// Select
	let selectValue = $state('classic');
	let selectError = $state(false);

	// Skeleton
	let skeletonVariant = $state<'card' | 'text' | 'block'>('card');

	// TileGrid
	let gridCols = $state(4);
	let gridRows = $state(3);
	let gridFilled = $state(true);
	let gridTiles = $derived(
		gridFilled
			? Array.from({ length: gridCols * gridRows }, (_, i) => FOREVER_FALL.tiles[i % FOREVER_FALL.tiles.length])
			: undefined
	);
</script>

<svelte:head>
	<title>Components — RWBY Design System</title>
	<meta
		name="description"
		content="Live playgrounds for every component in @rwby/design-core."
	/>
</svelte:head>

<h1
	class="font-display text-4xl font-bold tracking-tight text-[var(--ra-ink-hi)]"
>
	Components
</h1>
<p class="mt-2 max-w-2xl text-sm text-[var(--ra-ink-lo)]">
	Every component in <code class="font-mono text-xs">@rwby/design-core</code>,
	wired to live controls. Each playground mutates real props through Svelte 5
	state, so what you tweak is what renders.
</p>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				Button
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Three variants with rarity-lit borders. The click handler forwards from
				the root element — watch the counter.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Variant</span>
				<select class={FIELD_CLASS} bind:value={buttonVariant}>
					<option value="primary">primary</option>
					<option value="ghost">ghost</option>
					<option value="danger">danger</option>
				</select>
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Rarity</span>
				<select class={FIELD_CLASS} bind:value={buttonRarity}>
					<option value="">none</option>
					{#each CHAR_TIERS as tier, i (tier)}
						<option value={String(i)}>{i} · {tier}</option>
					{/each}
				</select>
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Size</span>
				<select class={FIELD_CLASS} bind:value={buttonSize}>
					<option value="sm">sm</option>
					<option value="md">md</option>
					<option value="lg">lg</option>
				</select>
			</label>
		</div>
		<div class="flex flex-wrap items-center gap-4">
			<Button
				variant={buttonVariant}
				rarity={buttonRarityValue}
				size={buttonSize}
				onclick={() => (buttonClicks += 1)}
			>
				Signal Beacon
			</Button>
			<span class="font-mono text-xs text-[var(--ra-ink-lo)]">
				onclick fired {buttonClicks}×
			</span>
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				RarityBadge
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Tier label lit from the rarity namespace — flip Grimm to read the
				--ra-grimm-* scale.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Rarity</span>
				<select class={FIELD_CLASS} bind:value={badgeRarity}>
					{#each CHAR_TIERS as _, i (i)}
						<option value={i}>{i} · {tierName(i, badgeGrimm)}</option>
					{/each}
				</select>
			</label>
			<label class="flex items-center gap-1.5 pb-1.5">
				<input type="checkbox" class={CHECK_CLASS} bind:checked={badgeGrimm} />
				<span class={LABEL_CLASS}>Grimm</span>
			</label>
		</div>
		<div class="flex flex-wrap items-center gap-4">
			<RarityBadge rarity={badgeRarity} grimm={badgeGrimm} />
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				Panel
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Stone is the default; void sits on canvas-0; parchment carries the
				warm lore-ink. A rarity lights the border.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Variant</span>
				<select class={FIELD_CLASS} bind:value={panelVariant}>
					<option value="stone">stone</option>
					<option value="void">void</option>
					<option value="parchment">parchment</option>
				</select>
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Rarity</span>
				<select class={FIELD_CLASS} bind:value={panelRarity}>
					<option value="">none</option>
					{#each CHAR_TIERS as tier, i (tier)}
						<option value={String(i)}>{i} · {tier}</option>
					{/each}
				</select>
			</label>
		</div>
		<Panel variant={panelVariant} rarity={panelRarityValue}>
			{#snippet header()}
				<span>Beacon Watchtower</span>
			{/snippet}
			<p class="text-sm">
				Panel content inherits the surface palette — switch the variant above
				and watch the inset repaint.
			</p>
		</Panel>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				GameCard
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				The tier frames the border and glow; legendary and collector are holo
				by default, and holo can be forced on any tier.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Rarity</span>
				<select class={FIELD_CLASS} bind:value={cardRarity}>
					{#each CHAR_TIERS as _, i (i)}
						<option value={i}>{i} · {tierName(i, cardGrimm)}</option>
					{/each}
				</select>
			</label>
			<label class="flex items-center gap-1.5 pb-1.5">
				<input type="checkbox" class={CHECK_CLASS} bind:checked={cardGrimm} />
				<span class={LABEL_CLASS}>Grimm</span>
			</label>
			<label class="flex items-center gap-1.5 pb-1.5">
				<input type="checkbox" class={CHECK_CLASS} bind:checked={cardHolo} />
				<span class={LABEL_CLASS}>Holo</span>
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>IV {cardIv}%</span>
				<input type="range" min="0" max="100" bind:value={cardIv} class={RANGE_CLASS} />
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>LV {cardLevel}</span>
				<input type="range" min="1" max="99" bind:value={cardLevel} class={RANGE_CLASS} />
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Size</span>
				<select class={FIELD_CLASS} bind:value={cardSize}>
					<option value="sm">sm</option>
					<option value="md">md</option>
					<option value="lg">lg</option>
				</select>
			</label>
		</div>
		<div class="flex flex-wrap items-start gap-5">
			<GameCard
				icon={(cardGrimm ? GRIMM_TIER_ART : TIER_ART)[cardRarity] ?? TIER_ART[0]}
				name={tierName(cardRarity, cardGrimm)}
				rarity={cardRarity}
				grimm={cardGrimm}
				holo={cardHolo}
				iv={cardIv}
				level={cardLevel}
				size={cardSize}
			/>
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				CardFan
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				A hand of cards: tilted out from the middle, dealt in on arrival, and
				the pointed card comes to the front. Overlap is the
				--ra-fan-overlap variable, so pages tighten it per breakpoint.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Tilt {fanTilt}°</span>
				<input type="range" min="0" max="15" bind:value={fanTilt} class={RANGE_CLASS} />
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Drop {fanDrop}px</span>
				<input type="range" min="0" max="16" bind:value={fanDrop} class={RANGE_CLASS} />
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Overlap {fanOverlap}px</span>
				<input type="range" min="0" max="48" bind:value={fanOverlap} class={RANGE_CLASS} />
			</label>
		</div>
		<div class="py-6">
			<CardFan
				items={FAN_TIERS}
				tilt={fanTilt}
				drop={fanDrop}
				style="--ra-fan-overlap: {fanOverlap}px"
			>
				{#snippet card(rarity)}
					<GameCard
						icon={TIER_ART[rarity] ?? TIER_ART[0]}
						name={tierName(rarity, false)}
						{rarity}
						level={12}
						iv={90}
						size="sm"
					/>
				{/snippet}
			</CardFan>
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				StatBlock
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Label/value pair in the display and mono faces — type into the
				controls.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Label</span>
				<input type="text" class={FIELD_CLASS} bind:value={statLabel} />
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Value</span>
				<input type="text" class={FIELD_CLASS} bind:value={statValue} />
			</label>
		</div>
		<div class="flex flex-wrap items-center gap-6">
			<StatBlock label={statLabel} value={statValue} icon="◆" />
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				ProgressBar
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Health, lien and xp fills come straight from tokens — drag the value.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Value {barValue}</span>
				<input type="range" min="0" max="100" bind:value={barValue} class={RANGE_CLASS} />
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Variant</span>
				<select class={FIELD_CLASS} bind:value={barVariant}>
					<option value="health">health</option>
					<option value="lien">lien</option>
					<option value="xp">xp</option>
				</select>
			</label>
		</div>
		<div class="max-w-md">
			<ProgressBar value={barValue} max={100} variant={barVariant} />
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				LienAmount
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Formatted with Intl and the Ⱡ mark — the mono tabular face of the
				economy.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Amount {lienAmount}</span>
				<input
					type="range"
					min="0"
					max="99999"
					step="100"
					bind:value={lienAmount}
					class={RANGE_CLASS}
				/>
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Size</span>
				<select class={FIELD_CLASS} bind:value={lienSize}>
					<option value="sm">sm</option>
					<option value="md">md</option>
					<option value="lg">lg</option>
				</select>
			</label>
		</div>
		<div class="flex flex-wrap items-center gap-6">
			<LienAmount amount={lienAmount} size={lienSize} />
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				Toaster
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Wired to the real <code class="font-mono">toasts</code> store — each
				button adds a flavor; toasts auto-dismiss after five seconds.
			</p>
		{/snippet}
		<div class="flex flex-wrap items-center gap-3">
			<Button
				size="sm"
				onclick={() =>
					toasts.add({
						title: 'Heads up',
						body: 'Recon report from the field',
						flavor: 'info'
					})}
			>
				Info toast
			</Button>
			<Button
				size="sm"
				onclick={() =>
					toasts.add({
						title: 'Quest complete',
						body: 'Relics secured',
						flavor: 'success'
					})}
			>
				Success toast
			</Button>
			<Button
				size="sm"
				variant="danger"
				onclick={() =>
					toasts.add({
						title: 'Grimm breach',
						body: 'The perimeter is failing',
						flavor: 'danger'
					})}
			>
				Danger toast
			</Button>
			<Button
				size="sm"
				variant="ghost"
				onclick={() => toasts.add({ title: 'Unflavored', body: 'Edged with --ra-line' })}
			>
				Plain toast
			</Button>
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				TopNav and NavBar
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				The site header and the section bar under it. Narrow the window past
				the breakpoint to fold the header links into the menu; the section bar
				scrolls sideways with faded edges instead. Both take the current path
				and light the longest matching link.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Current path</span>
				<select class={FIELD_CLASS} bind:value={navPath}>
					{#each SECTION_ITEMS as item (item.href)}
						<option value={item.href}>{item.href}</option>
					{/each}
					<option value="/demo/stats/">/demo/stats/</option>
					<option value="/demo/guide/">/demo/guide/</option>
				</select>
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Collapse below</span>
				<select class={FIELD_CLASS} bind:value={navCollapse}>
					<option value="md">md</option>
					<option value="lg">lg</option>
				</select>
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Section bar</span>
				<select class={FIELD_CLASS} bind:value={navOrientation}>
					<option value="horizontal">horizontal</option>
					<option value="vertical">vertical</option>
				</select>
			</label>
			<label class="flex items-center gap-1.5 pb-1.5">
				<input type="checkbox" class={CHECK_CLASS} bind:checked={navBadge} />
				<span class={LABEL_CLASS}>Badge</span>
			</label>
			<span class="pb-1.5 font-mono text-xs text-[var(--ra-ink-lo)]">menu open: {navOpen}</span>
		</div>
		<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
		<div
			class="rounded-[var(--ra-radius-md)] border border-[var(--ra-line)] bg-[var(--ra-canvas-0)]"
			onclick={demoRoute}
		>
			<TopNav
				items={NAV_ITEMS}
				path={navPath.startsWith('/demo/market/') ? '/demo/market/' : navPath}
				collapse={navCollapse}
				width="full"
				label="Demo"
				class="!relative"
				bind:open={navOpen}
			>
				{#snippet brand()}
					<span class="font-display text-lg font-bold tracking-tight text-[var(--ra-ink-hi)]">
						RWBY <span class="text-[var(--ra-torch)]">Adventures</span>
					</span>
				{/snippet}
				{#snippet actions()}
					<div class="hidden sm:block"><Button size="sm">Add to Discord</Button></div>
				{/snippet}
				{#snippet wideActions()}
					<span class="text-sm text-[var(--ra-ink-lo)]">Ruby</span>
				{/snippet}
				{#snippet menu()}
					<Button class="w-full">Add to Discord</Button>
				{/snippet}
			</TopNav>
			<div class="border-b border-[var(--ra-line)] px-4 py-2 {navOrientation === 'vertical' ? 'w-56' : ''}">
				<NavBar
					items={sectionItems}
					path={navPath}
					label="Demo sections"
					title="Market"
					orientation={navOrientation}
				/>
			</div>
			<p class="px-4 py-6 text-sm text-[var(--ra-ink-lo)]">Page content.</p>
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				Modal
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Escape or a backdrop click closes; the void panel lights with the
				chosen rarity.
			</p>
		{/snippet}
		<div class="flex flex-wrap items-center gap-4">
			<Button onclick={() => (modalOpen = true)}>Open modal</Button>
			<span class="font-mono text-xs text-[var(--ra-ink-lo)]">
				open: {modalOpen}
			</span>
		</div>
		<Modal open={modalOpen} title="Join the hunt?" onclose={() => (modalOpen = false)}>
			<p class="text-sm text-[var(--ra-ink-lo)]">
				Team RWBY is forming a party for the Emerald Forest raid. Slots are
				limited — confirm your loadout.
			</p>
			<div class="mt-4 flex justify-end gap-2">
				<Button variant="ghost" onclick={() => (modalOpen = false)}>Cancel</Button>
				<Button
					onclick={() => {
						modalOpen = false;
						toasts.add({ title: 'Joined', body: 'Loadout locked in', flavor: 'success' });
					}}
				>
					Confirm
				</Button>
			</div>
		</Modal>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				Tabs
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Two-way bound value — the active tab underlines with the torch token.
			</p>
		{/snippet}
		<div class="mb-4">
			<Tabs items={TAB_ITEMS} bind:value={activeTab} />
		</div>
		<p class="font-mono text-xs text-[var(--ra-ink-lo)]">
			selected: {activeTab}
		</p>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				Input
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Two-way binding; the error state flips the border to --ra-danger.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex items-center gap-1.5 pb-1.5">
				<input type="checkbox" class={CHECK_CLASS} bind:checked={inputError} />
				<span class={LABEL_CLASS}>Show error</span>
			</label>
		</div>
		<div class="flex flex-wrap items-end gap-6">
			<div class="w-64">
				<Input
					label="Hero Name"
					bind:value={inputValue}
					error={inputError ? 'That name is taken' : undefined}
				/>
			</div>
			<span class="font-mono text-xs text-[var(--ra-ink-lo)]">
				value: "{inputValue}"
			</span>
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				Select
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				A native select dressed like Input, for one choice out of a list.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex items-center gap-1.5 pb-1.5">
				<input type="checkbox" class={CHECK_CLASS} bind:checked={selectError} />
				<span class={LABEL_CLASS}>Show error</span>
			</label>
		</div>
		<div class="flex flex-wrap items-end gap-6">
			<div class="w-64">
				<Select
					label="Box"
					bind:value={selectValue}
					options={[
						{ value: 'classic', label: 'Classic' },
						{ value: 'rare', label: 'Rare' },
						{ value: 'special', label: 'Special' }
					]}
					error={selectError ? 'That box is empty' : undefined}
				/>
			</div>
			<span class="font-mono text-xs text-[var(--ra-ink-lo)]">
				value: "{selectValue}"
			</span>
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				Skeleton
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Pulse placeholders in three shapes — pick the variant.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Variant</span>
				<select class={FIELD_CLASS} bind:value={skeletonVariant}>
					<option value="card">card</option>
					<option value="text">text</option>
					<option value="block">block</option>
				</select>
			</label>
		</div>
		<div class="w-full max-w-xs">
			<Skeleton variant={skeletonVariant} />
		</div>
	</Panel>
</section>

<section class="mt-12">
	<Panel>
		{#snippet header()}
			<h2
				class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]"
			>
				TileGrid
			</h2>
			<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
				Dungeon cell grid — resize it or toggle the demo tiles.
			</p>
		{/snippet}
		<div class="mb-4 flex flex-wrap items-end gap-3">
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Columns</span>
				<select class={FIELD_CLASS} bind:value={gridCols}>
					{#each [2, 3, 4, 5, 6, 7, 8] as n (n)}
						<option value={n}>{n}</option>
					{/each}
				</select>
			</label>
			<label class="flex flex-col gap-1">
				<span class={LABEL_CLASS}>Rows</span>
				<select class={FIELD_CLASS} bind:value={gridRows}>
					{#each [1, 2, 3, 4] as n (n)}
						<option value={n}>{n}</option>
					{/each}
				</select>
			</label>
			<label class="flex items-center gap-1.5 pb-1.5">
				<input type="checkbox" class={CHECK_CLASS} bind:checked={gridFilled} />
				<span class={LABEL_CLASS}>Fill tiles</span>
			</label>
		</div>
		<div class="w-full max-w-sm">
			<TileGrid cols={gridCols} rows={gridRows} tiles={gridTiles} current={gridFilled ? 0 : undefined} />
		</div>
	</Panel>
</section>

<Toaster />

<script lang="ts">
	import { GameCard, tierName } from '@rwby/design-core';
	import { ART, GRIMM_TIER_ART, TIER_ART } from '../../../lib/demo';

	const canvasTokens = [
		{ token: '--ra-canvas-0', hex: '#120A1C', role: 'page background (deepest)' },
		{ token: '--ra-canvas-1', hex: '#1B1029', role: 'base surface' },
		{ token: '--ra-canvas-2', hex: '#241539', role: 'raised panel' },
		{ token: '--ra-canvas-3', hex: '#2E1C49', role: 'hover/pressed' },
		{ token: '--ra-canvas-4', hex: '#392258', role: "borders, active elements (the game's original)" },
		{ token: '--ra-canvas-5', hex: '#4A2E73', role: 'highlight' },
		{ token: '--ra-canvas-6', hex: '#5D3B92', role: 'strong accents, glows' }
	];

	const inkTokens = [
		{ token: '--ra-ink-hi', hex: '#F2ECFA' },
		{ token: '--ra-ink', hex: '#CFC3E0' },
		{ token: '--ra-ink-lo', hex: '#9C8FB5' },
		{ token: '--ra-ink-faint', hex: '#6E6288' }
	];

	const torchTokens = [
		{ token: '--ra-torch-dim', hex: '#A86F1D' },
		{ token: '--ra-torch', hex: '#F2A93B' },
		{ token: '--ra-torch-bright', hex: '#FFC55C' }
	];

	const charTiers = [
		{ tier: 'common', dim: '#5C5C66', core: '#808080', bright: '#B4B4BF' },
		{ tier: 'uncommon', dim: '#4FA80A', core: '#7CFC00', bright: '#A8FF57' },
		{ tier: 'rare', dim: '#4C93B8', core: '#87CEEB', bright: '#B4E3F7' },
		{ tier: 'very-rare', dim: '#9A4FC2', core: '#BA55D3', bright: '#D18BE8' },
		{ tier: 'legendary', dim: '#C7A414', core: '#FFD700', bright: '#FFE566' },
		{ tier: 'collector', dim: '#C22A2A', core: '#FF0000', bright: '#FF6666' }
	];

	const grimmTiers = [
		{ tier: 'normal', dim: '#5C5C66', core: '#808080', bright: '#B4B4BF' },
		{ tier: 'abnormal', dim: '#1E4A14', core: '#285300', bright: '#4C9E1F' },
		{ tier: 'sparse', dim: '#1B1B8B', core: '#00008B', bright: '#3D3DE0' },
		{ tier: 'freaky', dim: '#8E1D1D', core: '#B22222', bright: '#E04A4A' },
		{ tier: 'mysterious', dim: '#5C1578', core: '#800080', bright: '#B84DD8' },
		{ tier: 'bloody', dim: '#0A0A0A', core: '#121212', bright: '#3A1F1F' }
	];

	const teamTokens = [
		{ token: '--ra-team-red', hex: '#E3374A', role: 'Ruby — dungeons' },
		{ token: '--ra-team-white', hex: '#F5F3F7', role: 'Weiss — lore/status' },
		{ token: '--ra-team-black', hex: '#121016', role: 'Blake — void insets' },
		{ token: '--ra-team-yellow', hex: '#F5C542', role: 'Yang — market' }
	];

	const parchmentTokens = [
		{ token: '--ra-parchment', hex: '#EDE3CE' },
		{ token: '--ra-parchment-ink', hex: '#3A2E1E' }
	];

	const dustTokens = [
		{ token: '--ra-dust-dim', hex: '#3FA7B8' },
		{ token: '--ra-dust', hex: '#7FE3F0' },
		{ token: '--ra-dust-bright', hex: '#C8F7FF' }
	];

	const semanticTokens = [
		{ token: '--ra-surface', note: '= var(--ra-canvas-1) — page surfaces' },
		{ token: '--ra-surface-raised', note: '= var(--ra-canvas-2) — raised UI' },
		{ token: '--ra-ink', note: 'body text on dark' },
		{ token: '--ra-line', note: '= var(--ra-canvas-4) — hairlines, borders' },
		{ token: '--ra-link', note: '= var(--ra-torch) — links, CTAs' },
		{ token: '--ra-danger', note: '= var(--ra-team-red) — destructive states' },
		{ token: '--ra-success', note: '= var(--ra-rarity-uncommon) — positive states' },
		{ token: '--ra-danger-dim', note: 'danger shaded 40% toward team-black — health-bar depth, pressed danger' },
		{ token: '--ra-danger-bright', note: 'danger lifted 40% toward team-white — error text on dark surfaces' }
	];
</script>

{#snippet swatch(token: string, caption: string, role: string | undefined, blockClass: string)}
	<figure class="flex min-w-0 flex-col gap-1">
		<div class="rounded-[var(--ra-radius-md)] border border-[var(--ra-line)] {blockClass}" style="background: var({token});"></div>
		<figcaption class="flex min-w-0 flex-col leading-tight">
			<span class="break-all font-mono text-[11px] text-[var(--ra-ink-lo)]">{token}</span>
			<span class="break-all font-mono text-[11px] text-[var(--ra-ink-faint)]">{caption}</span>
			{#if role}<span class="text-[11px] text-[var(--ra-ink-faint)]">{role}</span>{/if}
		</figcaption>
	</figure>
{/snippet}

{#snippet head(title: string, note: string)}
	<h2 class="font-display text-2xl font-semibold tracking-tight text-[var(--ra-ink-hi)]">
		{title}
	</h2>
	<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">{note}</p>
{/snippet}

{#snippet tierCard(prefix: string, name: string, colors: { dim: string; core: string; bright: string })}
	<div class="flex flex-col gap-3 rounded-[var(--ra-radius-lg)] border border-[var(--ra-line)] bg-[var(--ra-canvas-1)] p-3">
		<div class="flex items-baseline justify-between gap-2">
			<h3 class="font-display text-base font-semibold" style="color: var({prefix}-bright);">
				{name}
			</h3>
			<code class="font-mono text-[10px] text-[var(--ra-ink-faint)]">{prefix}</code>
		</div>
		<div class="grid grid-cols-3 gap-2">
			{#each [['dim', colors.dim], ['core', colors.core], ['bright', colors.bright]] as [suffix, hex] (suffix)}
				{@render swatch(suffix === 'core' ? prefix : `${prefix}-${suffix}`, hex, undefined, 'h-12')}
			{/each}
		</div>
	</div>
{/snippet}

<svelte:head>
	<title>Foundations ▸ Color — RWBY Design System</title>
	<meta name="description" content="Live token swatches for every RWBY Adventures color family, rarity treatments, and the holo demo." />
</svelte:head>

<h1 class="font-display text-4xl font-bold tracking-tight text-[var(--ra-ink-hi)]">
	Color
</h1>
<p class="mt-2 max-w-2xl text-sm text-[var(--ra-ink-lo)]">
	Every swatch below reads its fill straight from a CSS custom property, so this page can never
	drift from <code class="font-mono text-xs">tokens.css</code>. Spec values appear only as
	documentation captions.
</p>

<section class="mt-12">
	{@render head('Dungeon canvas', '§5.1 — the purple ramp derived from the game’s original #392258.')}
	<div class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-4">
		{#each canvasTokens as t (t.token)}
			{@render swatch(t.token, t.hex, t.role, 'h-16')}
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('Ink', '§5.2 — text colors on dark.')}
	<div class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-4">
		{#each inkTokens as t (t.token)}
			{@render swatch(t.token, t.hex, undefined, 'h-16')}
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('Torchlight', '§5.3 — the interactive accent.')}
	<div class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-4">
		{#each torchTokens as t (t.token)}
			{@render swatch(t.token, t.hex, undefined, 'h-16')}
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('Character rarity', '§5.4 — each tier: dim (backgrounds/tints), core (the game’s canonical embed color), bright (text on dark).')}
	<div class="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
		{#each charTiers as t, i (t.tier)}
			{@render tierCard(`--ra-rarity-${t.tier}`, tierName(i), t)}
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('Grimm rarity', '§5.5 — the Grimm scale. Bloody is near-invisible on the purple canvas by design; its treatment carries the identity.')}
	<div class="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
		{#each grimmTiers as t, i (t.tier)}
			{@render tierCard(`--ra-grimm-${t.tier}`, tierName(i, true), t)}
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('RWBY four-color', '§5.6 — team accent identities. Subordinate to rarity: when a rarity and a team color appear together, rarity wins.')}
	<div class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-4">
		{#each teamTokens as t (t.token)}
			{@render swatch(t.token, t.hex, t.role, 'h-16')}
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('Dust crystals', 'The currency that buffs cards, ✨ in the forge and the dungeon. The glow carries the crystal’s shine.')}
	<div class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-4">
		{#each dustTokens as t (t.token)}
			{@render swatch(t.token, t.hex, undefined, 'h-16')}
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('Panel parchment', 'Warm light-sand inset reserved for lore/quest flavor text (Panel variant “parchment”).')}
	<div class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-4">
		{#each parchmentTokens as t (t.token)}
			{@render swatch(t.token, t.hex, undefined, 'h-16')}
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('Semantic layer', '§5.8 — the only names page code should reference for non-rarity UI. Pages never hardcode a ramp step.')}
	<div class="mt-4 grid grid-cols-[repeat(auto-fill,minmax(10rem,1fr))] gap-4">
		{#each semanticTokens as t (t.token)}
			{@render swatch(t.token, t.note, undefined, 'h-12')}
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('Rarity treatments — character tiers', '§5.7 — GameCard applies the tier’s --frame gradient border and --glow shadow. Legendary and collector are holo by default.')}
	<div class="mt-4 flex flex-wrap items-start gap-5">
		{#each charTiers as t, i (t.tier)}
			<div class="flex flex-col gap-2">
				<GameCard icon={TIER_ART[i]} name={tierName(i)} rarity={i} size="sm" />
				<code class="font-mono text-[10px] text-[var(--ra-ink-faint)]">
					var(--ra-rarity-{t.tier}-frame / -glow)
				</code>
			</div>
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('Rarity treatments — Grimm tiers', 'Bloody legibility: the tier’s fill is #121212 by design, so the crimson frame and glow (see the card) carry its identity — never rely on the fill alone.')}
	<div class="mt-4 flex flex-wrap items-start gap-5">
		{#each grimmTiers as t, i (t.tier)}
			<div class="flex flex-col gap-2">
				<GameCard icon={GRIMM_TIER_ART[i]} name={tierName(i, true)} rarity={i} grimm size="sm" />
				<code class="font-mono text-[10px] text-[var(--ra-ink-faint)]">
					var(--ra-grimm-{t.tier}-frame / -glow)
				</code>
			</div>
		{/each}
	</div>
</section>

<section class="mt-12">
	{@render head('Holo demo', 'The holo shimmer overlay is reserved for legendary and collector tiers, and any card flagged holo — this rare card is flagged.')}
	<div class="mt-4 flex flex-wrap items-center gap-6">
		<GameCard icon={ART.blake} name="Blake Belladonna" rarity={2} holo iv={97} level={42} />
		<p class="max-w-sm text-sm text-[var(--ra-ink-lo)]">
			The <code class="font-mono text-xs">.ra-holo</code> foil sits over the art only: a white sheen
			plus an iridescent layer built from the rarity palette itself, blended in overlay mode. It
			sweeps once every six seconds, faster while hovered, and stays still under
			<code class="font-mono text-xs">prefers-reduced-motion</code>.
		</p>
	</div>
</section>

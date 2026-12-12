<script lang="ts">
	import { Panel, EASE_OUT, EASE_SPRING } from '@rwby/design-core';

	const motionTokens = [
		{ token: '--ra-duration-fast', value: '150ms', use: 'quick hover/press feedback' },
		{ token: '--ra-duration-base', value: '250ms', use: 'standard transitions' },
		{ token: '--ra-duration-slow', value: '350ms', use: 'entrances and larger moves' },
		{ token: '--ra-ease-out', value: 'cubic-bezier(0.22, 1, 0.36, 1)', use: 'default interaction easing' },
		{ token: '--ra-ease-spring', value: 'cubic-bezier(0.34, 1.56, 0.64, 1)', use: 'legendary/pack moments' }
	];

	const radiusTokens = [
		{ token: '--ra-radius-sm', value: '6px' },
		{ token: '--ra-radius-md', value: '10px' },
		{ token: '--ra-radius-lg', value: '16px' }
	];

	type DemoKey = 'shimmer' | 'pulse' | 'step';
	let plays = $state<Record<DemoKey, number>>({ shimmer: 0, pulse: 0, step: 0 });

	function play(key: DemoKey) {
		plays[key] += 1;
	}

	function isA(runs: number): boolean {
		return runs % 2 === 1;
	}

	function isB(runs: number): boolean {
		return runs > 0 && runs % 2 === 0;
	}

	function chipStyle(token: string): string {
		return token.startsWith('--ra-duration')
			? `transition: transform var(${token}) var(--ra-ease-out);`
			: `transition: transform var(--ra-duration-base) var(${token});`;
	}
</script>

{#snippet head(title: string, note: string)}
	<h2 class="font-display text-lg font-bold uppercase tracking-widest text-[var(--ra-ink-hi)]">
		{title}
	</h2>
	<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">{note}</p>
{/snippet}

<svelte:head>
	<title>Foundations ▸ Motion — RWBY Design System</title>
	<meta name="description" content="Motion tokens and the holo-shimmer, glow-pulse and tile-step keyframes of the RWBY Adventures kit." />
</svelte:head>

<h1 class="font-display text-2xl font-bold uppercase tracking-wide text-[var(--ra-ink-hi)]">
	Motion
</h1>
<p class="mt-2 max-w-2xl text-sm text-[var(--ra-ink-lo)]">
	Snappy arcade (§7): interactions run 150–350 ms on the out easing; legendary and pack moments get
	the spring. All three shipped keyframes are demoed below — hover a demo or press its Play button.
</p>

<section class="mt-12">
	{@render head('Motion tokens', 'Five tokens cover timing and feel. Hover a row to see the chip move with that token’s duration/easing.')}
	<div class="mt-4 overflow-hidden rounded-[var(--ra-radius-lg)] border border-[var(--ra-line)]">
		<div class="grid grid-cols-[minmax(11rem,1fr)_minmax(11rem,1.2fr)_minmax(9rem,1fr)_3rem] gap-x-4 bg-[var(--ra-canvas-2)] px-4 py-2 font-display text-xs font-semibold uppercase tracking-wider text-[var(--ra-ink-faint)]">
			<span>Token</span>
			<span>Value</span>
			<span>Use</span>
			<span>Live</span>
		</div>
		{#each motionTokens as t (t.token)}
			<div class="token-row grid grid-cols-[minmax(11rem,1fr)_minmax(11rem,1.2fr)_minmax(9rem,1fr)_3rem] items-center gap-x-4 border-t border-[var(--ra-line)] px-4 py-2">
				<code class="break-all font-mono text-xs text-[var(--ra-ink)]">{t.token}</code>
				<code class="break-all font-mono text-xs text-[var(--ra-ink-faint)]">{t.value}</code>
				<span class="text-xs text-[var(--ra-ink-lo)]">{t.use}</span>
				<span class="chip justify-self-start" style={chipStyle(t.token)}></span>
			</div>
		{/each}
	</div>
	<p class="mt-3 text-xs text-[var(--ra-ink-faint)]">
		GSAP consumers (www): <code class="font-mono text-[11px]">EASE_OUT</code> = “{EASE_OUT}”
		(default) and <code class="font-mono text-[11px]">EASE_SPRING</code> = “{EASE_SPRING}” for
		legendary moments — exported from <code class="font-mono text-[11px]">@rwby/design-core</code>.
	</p>
</section>

<section class="mt-12">
	{@render head('Keyframe demos', 'Keyframes live in primitives.css; demo elements reference them by name.')}
	<div class="mt-4 grid gap-6">
		<Panel>
			{#snippet header()}
				<div class="flex flex-wrap items-baseline justify-between gap-2">
					<h3 class="font-mono text-sm font-semibold text-[var(--ra-ink-hi)]">holo-shimmer</h3>
					<span class="text-xs text-[var(--ra-ink-faint)]">one sheen sweep per hover / Play</span>
				</div>
			{/snippet}
			<div class="flex flex-wrap items-center gap-4">
				<div
					class="stage flex h-32 w-64 items-center justify-center"
					class:play-a={isA(plays.shimmer)}
					class:play-b={isB(plays.shimmer)}
				>
					<span class="font-display text-sm font-semibold uppercase tracking-widest text-[var(--ra-ink-hi)]">
						Holo sheen
					</span>
				</div>
				<button type="button" class="trigger" onclick={() => play('shimmer')}>Play</button>
			</div>
		</Panel>

		<Panel>
			{#snippet header()}
				<div class="flex flex-wrap items-baseline justify-between gap-2">
					<h3 class="font-mono text-sm font-semibold text-[var(--ra-ink-hi)]">glow-pulse</h3>
					<span class="text-xs text-[var(--ra-ink-faint)]">pulses while hovered / three pulses on Play</span>
				</div>
			{/snippet}
			<div class="flex flex-wrap items-center gap-4">
				<div
					class="pulse-demo flex h-24 w-64 items-center justify-center"
					class:play-a={isA(plays.pulse)}
					class:play-b={isB(plays.pulse)}
				>
					<span class="font-display text-sm font-semibold uppercase tracking-widest text-[var(--ra-torch)]">
						Legendary pulse
					</span>
				</div>
				<button type="button" class="trigger" onclick={() => play('pulse')}>Play</button>
			</div>
		</Panel>

		<Panel>
			{#snippet header()}
				<div class="flex flex-wrap items-baseline justify-between gap-2">
					<h3 class="font-mono text-sm font-semibold text-[var(--ra-ink-hi)]">tile-step</h3>
					<span class="text-xs text-[var(--ra-ink-faint)]">tiles hop while hovered / three hops on Play (staggered)</span>
				</div>
			{/snippet}
			<div class="flex flex-wrap items-center gap-4">
				<div
					class="tile-stage flex gap-2"
					class:play-a={isA(plays.step)}
					class:play-b={isB(plays.step)}
				>
					{#each [0, 1, 2, 3, 4] as i (i)}
						<span class="tile h-10 w-10" style="animation-delay: {i * 60}ms;" aria-hidden="true"></span>
					{/each}
				</div>
				<button type="button" class="trigger" onclick={() => play('step')}>Play</button>
			</div>
		</Panel>
	</div>
</section>

<section class="mt-12">
	{@render head('Radius', '§7 shape tokens used across the kit.')}
	<div class="mt-4 flex flex-wrap items-center gap-6">
		{#each radiusTokens as t (t.token)}
			<div class="flex items-center gap-3">
				<span class="h-10 w-10 border border-[var(--ra-torch-dim)] bg-[var(--ra-canvas-3)]" style="border-radius: var({t.token});"></span>
				<div class="font-mono text-[11px] leading-tight text-[var(--ra-ink-faint)]">
					<div>{t.token}</div>
					<div>{t.value}</div>
				</div>
			</div>
		{/each}
	</div>
</section>

<style>
	/* Demo CSS references the global keyframes from primitives.css by name. */

	.chip {
		display: block;
		width: 1.25rem;
		height: 1.25rem;
		border-radius: var(--ra-radius-sm);
		background: var(--ra-torch);
	}

	.token-row:hover .chip {
		transform: translateX(1.5rem);
	}

	.trigger {
		display: inline-flex;
		align-items: center;
		padding: 0.375rem 0.875rem;
		border: 1px solid var(--ra-line);
		border-radius: var(--ra-radius-md);
		background-color: var(--ra-surface);
		color: var(--ra-ink);
		font-family: var(--ra-font-display);
		font-size: 0.75rem;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		cursor: pointer;
		transition:
			transform var(--ra-duration-fast) var(--ra-ease-out),
			border-color var(--ra-duration-fast) var(--ra-ease-out),
			color var(--ra-duration-fast) var(--ra-ease-out);
	}

	.trigger:hover {
		border-color: var(--ra-torch);
		color: var(--ra-torch-bright);
		transform: translateY(-1px);
	}

	.trigger:active {
		transform: translateY(0);
	}

	.stage {
		background-color: var(--ra-canvas-1);
		border: 1px solid var(--ra-line);
		border-radius: var(--ra-radius-lg);
		background-image: linear-gradient(
			115deg,
			transparent 30%,
			color-mix(in oklab, var(--ra-ink-hi) 25%, transparent) 45%,
			color-mix(in oklab, var(--ra-ink-hi) 45%, transparent) 50%,
			color-mix(in oklab, var(--ra-ink-hi) 25%, transparent) 55%,
			transparent 70%
		);
		background-size: 200% 100%;
		background-position: 200% 0;
	}

	.stage.play-a,
	.stage.play-b {
		animation: holo-shimmer 1.5s var(--ra-ease-out);
	}

	.stage:hover {
		animation: holo-shimmer 1.5s var(--ra-ease-out);
	}

	.pulse-demo {
		background-color: var(--ra-canvas-2);
		border: 1px solid var(--ra-line);
		border-radius: var(--ra-radius-lg);
	}

	.pulse-demo.play-a,
	.pulse-demo.play-b {
		animation: glow-pulse var(--ra-duration-slow) var(--ra-ease-spring) 3;
	}

	.pulse-demo:hover {
		animation: glow-pulse var(--ra-duration-slow) var(--ra-ease-out) infinite;
	}

	.tile {
		background: var(--ra-canvas-3);
		border: 1px solid var(--ra-line);
		border-radius: var(--ra-radius-sm);
	}

	.tile-stage.play-a .tile,
	.tile-stage.play-b .tile {
		animation: tile-step var(--ra-duration-slow) var(--ra-ease-spring) 3;
	}

	.tile-stage:hover .tile {
		animation: tile-step var(--ra-duration-slow) var(--ra-ease-out) infinite;
	}
</style>

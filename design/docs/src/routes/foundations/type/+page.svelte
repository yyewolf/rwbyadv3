<script lang="ts">
	import { Panel } from '@rwby/design-core';

	const SCALE = [0.75, 0.875, 1, 1.125, 1.375, 1.75, 2.25, 3];

	const faces = [
		{
			token: '--ra-font-display',
			cls: 'font-display',
			label: 'Chakra Petch',
			role: 'display/HUD: headings, buttons, labels, badges',
			weights: '600 · 700',
			sample: 'Ember Celica',
			sampleClass: 'font-semibold tracking-wider uppercase'
		},
		{
			token: '--ra-font-body',
			cls: 'font-body',
			label: 'Sora',
			role: 'body: paragraphs, descriptions, forms',
			weights: '400 · 600',
			sample: 'The beacon lights at dusk over the ruins of Mountain Glenn.',
			sampleClass: ''
		},
		{
			token: '--ra-font-mono',
			cls: 'font-mono',
			label: 'JetBrains Mono',
			role: 'stats: prices, IV%, numbers',
			weights: '500',
			sample: 'IV 98% · LV 42 · DMG 1,250',
			sampleClass: 'font-medium'
		}
	];
</script>

<svelte:head>
	<title>Foundations ▸ Type — RWBY Design System</title>
	<meta name="description" content="The RWBY Adventures type scale rendered live in Chakra Petch, Sora, and JetBrains Mono." />
</svelte:head>

<h1 class="font-display text-2xl font-bold uppercase tracking-wide text-[var(--ra-ink-hi)]">
	Type
</h1>
<p class="mt-2 max-w-2xl text-sm text-[var(--ra-ink-lo)]">
	The full scale — 0.75 / 0.875 / 1 / 1.125 / 1.375 / 1.75 / 2.25 / 3 rem (§6) — rendered live in
	each self-hosted face. Specimens are real text: the browser resolves the stacks from
	<code class="font-mono text-xs">--ra-font-*</code>, so what you see is what ships.
</p>

{#each faces as face (face.token)}
	<div class="mt-10">
		<Panel>
			{#snippet header()}
				<div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
					<h2 class="{face.cls} text-xl font-bold text-[var(--ra-ink-hi)]">
						{face.label}
					</h2>
					<code class="font-mono text-xs text-[var(--ra-ink-faint)]">{face.token}</code>
				</div>
				<p class="mt-1 text-xs text-[var(--ra-ink-faint)]">
					{face.role} — weights {face.weights}
				</p>
			{/snippet}
			<div>
				{#each SCALE as step (step)}
					<div class="flex flex-wrap items-baseline gap-x-4 gap-y-1 border-b border-[var(--ra-line)] py-3 last:border-b-0">
						<span class="w-28 shrink-0 font-mono text-xs text-[var(--ra-ink-lo)]">
							{step}rem / {step * 16}px
						</span>
						<span class="{face.cls} {face.sampleClass} min-w-0 break-words text-[var(--ra-ink-hi)]" style="font-size: {step}rem;">
							{face.sample}
						</span>
					</div>
				{/each}
			</div>
		</Panel>
	</div>
{/each}

<p class="mt-8 text-xs text-[var(--ra-ink-faint)]">
	Tailwind consumers get <code class="font-mono text-[11px]">font-display</code>,
	<code class="font-mono text-[11px]">font-body</code> and
	<code class="font-mono text-[11px]">font-mono</code> utilities generated from the
	<code class="font-mono text-[11px]">@theme</code> aliases; framework-agnostic consumers use the
	raw <code class="font-mono text-[11px]">--ra-font-*</code> stacks.
</p>

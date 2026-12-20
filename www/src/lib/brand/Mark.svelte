<!--
	The RWBY Adventures mark: a tilted card with a rose on its face, trailing
	rose petals (the old Ruby avatar's motif, without the character). `card`
	is the bot avatar and app icon; `rose` alone is the favicon, where the card
	frame is too small to read. Drawn on a 100 unit square with its own canvas
	background, inside a radius of about 40 so Discord's circle crop never
	clips it. design/brand holds the exported files; re-export them after any
	change here (see design/brand/README.md).
-->
<script lang="ts" module>
	export type MarkId = 'card' | 'rose';
</script>

<script lang="ts">
	let {
		id,
		size = 128,
		title = 'RWBY Adventures'
	}: { id: MarkId; size?: number; title?: string } = $props();

	// The background gradient id must be unique per instance: a page may
	// render the mark many times and SVG ids are document global.
	const uid = $props.id();
	const bg = `bg-${uid}`;

	// Drifting petals: position, rotation, scale. They fade as they trail off.
	const drift = [
		[74, 30, 30, 1],
		[80, 46, 60, 0.85],
		[72, 62, -20, 0.7]
	];
</script>

<!--
	The rose, side on like a pinned emblem: a crown of back petals, an open
	bud with a curled heart, two petals wrapping its sides, one in front, and
	a stem with a single leaf so it reads as a rose even when tiny. Dark seams
	between petals keep the shapes apart at small sizes. Drawn around 50,52 at
	scale s.
-->
{#snippet rose(cx: number, cy: number, s: number)}
	<g
		transform="translate({cx} {cy}) scale({s}) translate(-50 -52)"
		stroke="var(--ra-canvas-0)"
		stroke-width="1.8"
		stroke-linejoin="round"
	>
		<path
			d="M50 60 C49 72 47 80 44 88"
			fill="none"
			stroke="var(--ra-grimm-abnormal-bright)"
			stroke-width="3.5"
			stroke-linecap="round"
		/>
		<path
			d="M47.5 74 C55 65 65 66 71 70 C63 79 53 80 47.5 74 Z"
			fill="var(--ra-grimm-abnormal-bright)"
			stroke-width="1.4"
		/>
		<path d="M50 73.5 C57 71 63 70 68 70.5" fill="none" stroke-width="1" />
		<path
			d="M30 36 C26 22 38 13 50 17 C62 13 74 22 70 36 C62 32 38 32 30 36 Z"
			fill="var(--ra-grimm-freaky-dim)"
		/>
		<path
			d="M36 34 C36 24 44 20 50 22 C56 20 64 24 64 34 C58 38 42 38 36 34 Z"
			fill="var(--ra-rarity-collector-bright)"
		/>
		<path
			d="M50 25.5 C44.5 25.5 43.5 31 48.5 32 C54 33 56 28 52.5 26 M43 26 C39.5 29 40 34 44 35.5"
			fill="none"
			stroke="var(--ra-team-black)"
			stroke-width="1.8"
			stroke-linecap="round"
		/>
		<path
			d="M25 31 C21 46 32 58 48 61 C42 52 40 42 46 36 C38 32 31 29 25 31 Z"
			fill="var(--ra-grimm-freaky)"
		/>
		<path
			d="M75 31 C79 46 68 58 52 61 C58 52 60 42 54 36 C62 32 69 29 75 31 Z"
			fill="var(--ra-grimm-freaky)"
		/>
		<path
			d="M38 38 C38 52 44 60 50 62 C56 60 62 52 62 38 C56 43 44 43 38 38 Z"
			fill="var(--ra-team-red)"
		/>
	</g>
{/snippet}

<svg
	viewBox="0 0 100 100"
	width={size}
	height={size}
	role="img"
	aria-label={title}
	xmlns="http://www.w3.org/2000/svg"
>
	<defs>
		<radialGradient id={bg} cx="0.5" cy="0.42" r="0.72">
			<stop offset="0" stop-color="var(--ra-canvas-3)" />
			<stop offset="1" stop-color="var(--ra-canvas-0)" />
		</radialGradient>
	</defs>
	<rect width="100" height="100" fill="url(#{bg})" />

	{#if id === 'rose'}
		{@render rose(50, 50, 1.0)}
	{:else}
		<g transform="rotate(-10 46 52)">
			<rect x="23" y="20" width="44" height="64" rx="5" fill="var(--ra-canvas-5)" />
			<rect
				x="23"
				y="20"
				width="44"
				height="64"
				rx="5"
				fill="none"
				stroke="var(--ra-team-red)"
				stroke-width="3.5"
			/>
			{@render rose(45, 52, 0.62)}
		</g>
		{#each drift as [x, y, r, s], i (i)}
			<path
				d="M0 0 C-3 -3 -3 -8 0 -10 C3 -8 3 -3 0 0 Z"
				transform="translate({x} {y}) rotate({r}) scale({s * 1.1})"
				fill="var(--ra-team-red)"
				opacity={1 - i * 0.2}
			/>
		{/each}
	{/if}
</svg>

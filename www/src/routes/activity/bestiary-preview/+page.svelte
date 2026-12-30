<script lang="ts">
	// Dev-only: every dungeon Grimm side by side, drawn by the game's own
	// drawGrimm, plain and as an elite, with the warning its signature shows.
	// Renders nothing in a production build.
	import { onMount } from 'svelte';
	import { palette } from '@rwby/design-core';
	import { drawTele } from '../../../lib/arena/scene';
	import { drawGrimm, drawMound, outlined } from '../../../lib/arena/sprites';
	import type { Telegraph } from '../../../lib/arena/net';

	const dev = import.meta.env.DEV;
	const reduced =
		typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

	type Zone = Partial<Telegraph> & { k: string; r: number };
	type Entry = { id: string; name: string; body: string; move: string; wild?: boolean; tg: Zone[] };

	const rad = (d: number) => (d * Math.PI) / 180;
	const line = (deg: number, r: number, w: number): Zone => ({
		k: 'line',
		dx: Math.cos(rad(deg)),
		dy: Math.sin(rad(deg)),
		r,
		w
	});
	const at = (x: number, r: number): Zone => ({ k: 'circle', x, r });

	// Shapes and sizes as run_moves.go arms them, the player 150 px to the right.
	const ALL: Entry[] = [
		{ id: 'creep', name: 'Creep', body: 'beast', move: 'Burst', wild: true, tg: [at(0, 78)] },
		{
			id: 'ursa',
			name: 'Ursa',
			body: 'beast',
			move: 'Double swipe',
			wild: true,
			tg: [{ k: 'cone', r: 125, arc: rad(110) }]
		},
		{
			id: 'centinel',
			name: 'Centinel',
			body: 'beast',
			move: 'Burrow',
			wild: true,
			tg: [at(150, 58)]
		},
		{ id: 'apathy', name: 'Apathy', body: 'beast', move: 'Scream', wild: true, tg: [at(0, 165)] },
		{
			id: 'seer',
			name: 'Seer',
			body: 'flyer',
			move: 'Closing ring',
			wild: true,
			tg: [{ k: 'ring', x: 150, r: 62, r2: 150 }]
		},
		{
			id: 'beringel',
			name: 'Beringel',
			body: 'giant',
			move: 'Ground pound',
			wild: true,
			tg: [at(150, 92)]
		},
		{ id: 'beowolf', name: 'Beowolf', body: 'beast', move: 'Leap', tg: [at(150, 62)] },
		{ id: 'boarbatusk', name: 'Boarbatusk', body: 'beast', move: 'Roll', tg: [line(0, 440, 60)] },
		{ id: 'sabyr', name: 'Sabyr', body: 'beast', move: 'Double pounce', tg: [at(150, 50)] },
		{
			id: 'nevermore',
			name: 'Nevermore',
			body: 'flyer',
			move: 'Feather fan',
			tg: [{ k: 'cone', r: 240, arc: rad(64) }]
		},
		{ id: 'teryx', name: 'Teryx', body: 'flyer', move: 'Swoop', tg: [line(0, 290, 60)] },
		{ id: 'wyvern', name: 'Wyvern', body: 'flyer', move: 'Spawn', tg: [at(80, 34)] },
		{
			id: 'petra-geist',
			name: 'Petra Geist',
			body: 'flyer',
			move: 'Rock ball',
			tg: [line(0, 420, 52)]
		},
		{
			id: 'nuckelavee',
			name: 'Nuckelavee',
			body: 'giant',
			move: 'Long arms',
			tg: [line(-16, 280, 44), line(16, 280, 44)]
		},
		{
			id: 'queen-lancer',
			name: 'Queen Lancer',
			body: 'giant',
			move: 'Stingers',
			tg: [line(-14, 380, 24), line(0, 380, 24), line(14, 380, 24)]
		},
		{
			id: 'regular-deathstalker',
			name: 'Deathstalker',
			body: 'giant',
			move: 'Sting',
			tg: [line(0, 230, 48)]
		},
		{
			id: 'cenitaur',
			name: 'Cenitaur',
			body: 'giant',
			move: 'Rupture',
			tg: [at(82, 42), at(160, 42), at(238, 42), at(316, 42)]
		}
	];

	const W = 290;
	const H = 190;
	const OX = 92; // the Grimm's place on its canvas, in low-res pixels

	function draw(c: CanvasRenderingContext2D, g: Entry, t: number): void {
		c.imageSmoothingEnabled = false;
		c.fillStyle = palette.canvas2;
		c.fillRect(0, 0, W, H);
		const p = (t % 1.6) / 1.6;
		c.save();
		c.translate(OX, H / 2);
		for (const [i, z] of g.tg.entries())
			drawTele(c, { id: i, x: 0, y: 0, dx: 1, dy: 0, tt: 1, t: 1 - p, ...z }, t);
		c.restore();
		const put = (x: number, y: number, size: number, rim: string) => {
			const s = drawGrimm({ body: g.body, card: g.id, fx: 1, fy: 0 }, t, true);
			const d = Math.round(s.width * size);
			const o = outlined(s, rim);
			for (const [dx, dy] of [
				[1, 0],
				[-1, 0],
				[0, 1],
				[0, -1]
			])
				c.drawImage(o, x - d / 2 + dx, y - d / 2 + dy, d, d);
			c.drawImage(s, x - d / 2, y - d / 2, d, d);
		};
		put(OX, H / 2, 1, palette.canvas6);
		put(W - 56, H - 56, 1.2, palette.teamYellow);
		if (g.id === 'centinel') drawMound(c, OX + 36, H - 16, t);
	}

	const canvases: HTMLCanvasElement[] = $state([]);

	onMount(() => {
		let raf = 0;
		const frame = (ms: number) => {
			canvases.forEach((el, i) => {
				const c = el?.getContext('2d');
				if (c) draw(c, ALL[i], reduced ? 0.8 : ms / 1000);
			});
			if (!reduced) raf = requestAnimationFrame(frame);
		};
		raf = requestAnimationFrame(frame);
		return () => cancelAnimationFrame(raf);
	});
</script>

{#if dev}
	<main>
		<h1>Dungeon Grimm</h1>
		<p>Each with its signature's warning. The gold one is the elite.</p>
		<div class="grid">
			{#each ALL as g, i (g.id)}
				<figure>
					<canvas bind:this={canvases[i]} width={W} height={H}></canvas>
					<figcaption>
						<b>{g.name}</b>
						{g.move}{#if g.wild}<span>dungeon only</span>{/if}
					</figcaption>
				</figure>
			{/each}
		</div>
	</main>
{/if}

<style>
	main {
		min-height: 100vh;
		padding: 24px;
		background: var(--ra-canvas-0);
		color: var(--ra-ink-hi);
		font-family: var(--ra-font-body);
	}
	h1 {
		margin: 0;
		font-family: var(--ra-font-display);
		font-size: 22px;
	}
	p {
		color: var(--ra-ink-lo);
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
		gap: 14px;
	}
	figure {
		margin: 0;
	}
	canvas {
		width: 100%;
		display: block;
		image-rendering: pixelated;
		border-radius: var(--ra-radius-sm);
	}
	figcaption {
		padding: 6px 2px;
		color: var(--ra-ink-lo);
	}
	b {
		color: var(--ra-ink-hi);
	}
	span {
		margin-left: 8px;
		color: var(--ra-team-yellow);
	}
</style>

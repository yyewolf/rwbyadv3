<script lang="ts">
	// Dev-only: every dungeon room template drawn with the game's own tiles,
	// read straight from internal/dungeons/rooms. Renders nothing in a
	// production build. ?since=3 keeps the rooms added by a floor version,
	// ?theme=crypt dresses them all in one scenery theme.
	import { onMount } from 'svelte';
	import { TILE, drawRoomLayer } from '../../../lib/dungeon/drawRoom';
	import { THEMES, layScenery, type Theme } from '../../../lib/dungeon/scenery';
	import { LOW } from '../../../lib/arena/scene';

	type Room = { name: string; meta: string; rows: string[] };

	const dev = import.meta.env.DEV;
	const since = dev ? Number(new URLSearchParams(location.search).get('since') ?? 1) : 1;
	const asked = dev ? new URLSearchParams(location.search).get('theme') : null;
	const theme = THEMES.find((t) => t === asked) as Theme | undefined;
	const W = (15 * TILE) / LOW;
	const H = (9 * TILE) / LOW;

	// What a marker spawns; the game draws Grimm and pickups over the floor.
	const MARKS: Record<string, string> = {
		g: 'beast',
		G: 'giant',
		f: 'flyer',
		B: 'boss',
		C: 'chest',
		o: 'offer',
		$: 'Liens',
		'*': 'Dust'
	};

	let rooms = $state<Room[]>([]);

	onMount(async () => {
		if (!dev) return;
		const files = import.meta.glob('../../../../../internal/dungeons/rooms/*.txt', {
			query: '?raw',
			import: 'default'
		});
		const out: Room[] = [];
		for (const [path, load] of Object.entries(files)) {
			const lines = ((await load()) as string).trimEnd().split('\n');
			const head = lines.filter((l) => l.includes(':'));
			const added = Number(head.find((l) => l.startsWith('since:'))?.slice(6) ?? 1);
			if (added < since) continue;
			out.push({
				name: path.split('/').pop()!.replace('.txt', ''),
				meta: head.join(', '),
				rows: lines.filter((l) => l.startsWith('#'))
			});
		}
		rooms = out;
	});

	function paint(canvas: HTMLCanvasElement, rows: string[]) {
		const c = canvas.getContext('2d');
		if (!c) return;
		c.imageSmoothingEnabled = false;
		const tiles = rows.map((r) => r.replace(/[gGfBCo$*]/g, '.'));
		const dust = rows.some((r) => r.includes('*'));
		const scenery = layScenery(tiles, 0, 0, dust ? 'mine' : theme);
		drawRoomLayer(c, tiles, { locked: true, spk: true, t: 0, dust, scenery, ox: 0, oy: 0 });
	}

	function marks(rows: string[]) {
		return rows.flatMap((row, y) =>
			[...row].flatMap((ch, x) => (MARKS[ch] ? [{ x, y, label: MARKS[ch] }] : []))
		);
	}
</script>

{#if dev}
	<main>
		<h1>{rooms.length} dungeon rooms</h1>
		<div class="grid">
			{#each rooms as room (room.name)}
				<figure>
					<div class="stage">
						<canvas width={W} height={H} use:paint={room.rows}></canvas>
						{#each marks(room.rows) as m (`${m.x}-${m.y}`)}
							<span style="left: {((m.x + 0.5) / 15) * 100}%; top: {((m.y + 0.5) / 9) * 100}%">
								{m.label}
							</span>
						{/each}
					</div>
					<figcaption><b>{room.name}</b> {room.meta}</figcaption>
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
		margin: 0 0 16px;
		font-family: var(--ra-font-display);
		font-size: 22px;
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 340px), 1fr));
		gap: 18px;
	}
	figure {
		margin: 0;
	}
	.stage {
		position: relative;
	}
	canvas {
		display: block;
		width: 100%;
		image-rendering: pixelated;
		border: 1px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
	}
	span {
		position: absolute;
		transform: translate(-50%, -50%);
		padding: 0 4px;
		border-radius: 3px;
		background: color-mix(in srgb, var(--ra-canvas-0) 80%, transparent);
		font-size: 10px;
	}
	figcaption {
		margin-top: 6px;
		font-size: 12px;
		color: var(--ra-ink-lo);
	}
</style>

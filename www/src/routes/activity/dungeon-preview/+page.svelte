<script lang="ts">
	// Dev-only: the dungeon's Dust mine without a bot, a server or Discord.
	// Renders nothing in a production build. One page, everything on it:
	//
	//   · the mine room, drawn from dust-mine-1.txt's rows with the crystal
	//     marker lifted out (a live run's rows never contain '*': the server
	//     sends the crystal as the r<n>-d pickup, drawn here with the same
	//     drawPickup, glint and all),
	//   · the minimap with a seen dust room among the other rooms,
	//   · the end screen's loot table in both states, won and lost, built
	//     with the same endRows helper Dungeon.svelte uses.
	//
	// ?scene=room|won|lost shows one piece; anything else shows all three.
	import { onMount } from 'svelte';
	import { TILE, drawRoomLayer, drawPickup } from '../../../lib/dungeon/drawRoom';
	import { drawMinimap } from '../../../lib/dungeon/minimap';
	import { endRows } from '../../../lib/dungeon/loot';
	import { LOW } from '../../../lib/arena/scene';
	import type { DungeonEnd, MapRoom, PickupSnap } from '../../../lib/dungeon/types';

	const dev = import.meta.env.DEV;
	const scene = dev ? (new URLSearchParams(location.search).get('scene') ?? '') : '';
	const show = (want: string) => scene === '' || scene === want;

	// Read once at load, like the game does: the glint degrades per visit.
	const reduced =
		typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

	// dust-mine-1.txt minus the crystal marker: in a live run the server
	// removes the '*' from the rows and sends the crystal as a pickup.
	const MINE_ROWS = [
		'###############',
		'#.....d.d.....#',
		'#..d.......d..#',
		'#.....G.......#',
		'#.d.........d.#', // the crystal's tile: '.' where the template's '*' was
		'#.....g.......#',
		'#..d.......d..#',
		'#...g.....f...#',
		'###############'
	];
	// The crystal the template's marker became: r<room>-d on its tile centre,
	// two Dust on this visit's roll.
	const CRYSTAL: PickupSnap = { id: 'r3-d', k: 'dust', x: 7.5 * TILE, y: 4.5 * TILE, n: 2 };

	// A floor's corner with the mine seen through an open door.
	const MAP: MapRoom[] = [
		{ x: 0, y: 0, s: 'cleared', r: '' },
		{ x: 1, y: 0, s: 'seen', r: 'dust' },
		{ x: 2, y: 0, s: 'seen', r: 'boss' },
		{ x: 1, y: 1, s: 'here', r: '' },
		{ x: 0, y: 1, s: 'cleared', r: '' }
	];

	// The two end states the server's end message carries.
	const WON: DungeonEnd = {
		t: 'end',
		mode: 'dungeon',
		won: true,
		liens: 1204,
		dust: 2,
		dustLost: 0,
		boxes: { classic: 1 },
		practice: false
	};
	const LOST: DungeonEnd = {
		t: 'end',
		mode: 'dungeon',
		won: false,
		liens: 150,
		dust: 0,
		dustLost: 2,
		boxes: { classic: 1 },
		practice: false
	};

	let roomCanvas: HTMLCanvasElement | null = null;
	let mapCanvas: HTMLCanvasElement | null = null;

	onMount(() => {
		const c = roomCanvas?.getContext('2d');
		const m = mapCanvas?.getContext('2d');
		if (!c || !m) return;
		c.imageSmoothingEnabled = false;
		// The game's clock ticks in seconds; rAF hands over milliseconds.
		let raf = 0;
		const draw = (ms: number) => {
			const t = ms / 1000;
			drawRoomLayer(c, MINE_ROWS, { locked: false, spk: false, t, dust: true, ox: 0, oy: 0 });
			drawPickup(c, CRYSTAL.id, CRYSTAL.k, CRYSTAL.x / LOW, CRYSTAL.y / LOW, reduced ? 0 : t);
			if (reduced) return; // drawn once, still
			raf = requestAnimationFrame(draw);
		};
		raf = requestAnimationFrame(draw);
		drawMinimap(m, MAP, m.canvas.width - 12, 24);
		return () => cancelAnimationFrame(raf);
	});

	const wonRows = endRows(WON);
	const lostRows = endRows(LOST);
</script>

{#if dev}
	<main>
		<h1>Dust mine preview</h1>

		{#if show('room')}
			<section>
				<h2>The room</h2>
				<!-- the low canvas is twice the room's pixels: shown 1.5× here -->
				<div class="stage">
					<canvas
						bind:this={roomCanvas}
						width={(15 * TILE) / LOW}
						height={(9 * TILE) / LOW}
						class="room"
					></canvas>
					<!-- the crystal's floating sign, as the game draws it -->
					<span
						class="tag"
						style="left: {(CRYSTAL.x / LOW / ((15 * TILE) / LOW)) * 100}%; top: {(CRYSTAL.y /
							LOW /
							((9 * TILE) / LOW)) *
							100}%"
					>
						✨ {CRYSTAL.n}
					</span>
				</div>
			</section>
		{/if}

		{#if show('room')}
			<section>
				<h2>The minimap</h2>
				<canvas bind:this={mapCanvas} width="170" height="80" class="map"></canvas>
			</section>
		{/if}

		{#if show('won')}
			<section>
				<h2>The end screen, won</h2>
				<div class="banner">
					<h3>The run is won!</h3>
					<div>The boss room is cleared. Loot has been kept.</div>
					<table>
						<tbody>
							{#each wonRows as row, i (i)}
								<tr>
									<td class:dust={row.dust}>{row.label}</td>
									<td class="liens" class:dust={row.dust && row.n !== null}>
										{#if row.n !== null}{#if row.liens}{row.n.toLocaleString()}{:else if row.dust}✨ {row.n}{:else}{row.n}{/if}{/if}
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			</section>
		{/if}

		{#if show('lost')}
			<section>
				<h2>The end screen, lost</h2>
				<div class="banner">
					<h3>Knocked out.</h3>
					<div>The run ends here. Half of the loot was kept.</div>
					<table>
						<tbody>
							{#each lostRows as row, i (i)}
								<tr>
									<td class:dust={row.dust}>{row.label}</td>
									<td class="liens" class:dust={row.dust && row.n !== null}>
										{#if row.n !== null}{#if row.liens}{row.n.toLocaleString()}{:else if row.dust}✨ {row.n}{:else}{row.n}{/if}{/if}
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			</section>
		{/if}
	</main>
{/if}

<style>
	main {
		min-height: 100vh;
		padding: 24px;
		background: radial-gradient(ellipse at 50% 30%, var(--ra-canvas-2) 0%, var(--ra-canvas-0) 70%);
		color: var(--ra-ink-hi);
		font-family: var(--ra-font-body);
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 18px;
	}
	h1 {
		margin: 0;
		font-family: var(--ra-font-display);
		font-size: 22px;
	}
	h2 {
		margin: 0 0 8px;
		font-family: var(--ra-font-display);
		font-size: 15px;
		color: var(--ra-ink-lo);
	}
	section {
		display: flex;
		flex-direction: column;
		align-items: center;
	}
	.stage {
		position: relative;
		width: 720px;
		max-width: 94vw;
	}
	canvas.room {
		width: 100%;
		display: block;
		image-rendering: pixelated;
		border: 1px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
	}
	/* the pickup's sign, as the game's shopTag draws it */
	.tag {
		position: absolute;
		transform: translate(-50%, -190%);
		background: color-mix(in srgb, var(--ra-canvas-0) 85%, transparent);
		border: 1px solid var(--ra-torch-dim);
		border-radius: 3px;
		padding: 1px 6px;
		font-family: var(--ra-font-display);
		font-size: 12px;
		font-weight: 700;
		color: var(--ra-dust-bright);
		white-space: nowrap;
	}
	canvas.map {
		image-rendering: pixelated;
	}
	.banner {
		text-align: center;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 16px 26px;
		min-width: 280px;
	}
	.banner h3 {
		margin: 0 0 6px;
		font-family: var(--ra-font-display);
		font-size: 26px;
	}
	.banner div {
		color: var(--ra-ink-lo);
	}
	.banner table {
		margin: 8px auto 0;
		border-collapse: collapse;
		font-size: 14px;
	}
	.banner td {
		padding: 2px 10px;
		text-align: left;
	}
	.banner td.liens {
		text-align: right;
		color: var(--ra-team-yellow);
	}
	.banner td.dust {
		color: var(--ra-dust-bright);
	}
</style>

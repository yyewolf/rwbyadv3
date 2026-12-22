<script lang="ts">
	// Dev-only: shows the Activity's Home with canned data so it can be seen and
	// screenshotted without a bot, a database or Discord. Renders nothing in a
	// production build.
	import Home, { type HomeTarget } from '../../../lib/activity/Home.svelte';

	const dev = import.meta.env.DEV;

	// ?scene=busy shows everything live; ?scene=nocard a player without a card;
	// ?scene=new a player fresh from the welcome, their box unopened;
	// ?scene=steps a new player halfway through the getting started list;
	// the default is a quiet Home.
	const scene = dev ? (new URLSearchParams(location.search).get('scene') ?? '') : '';
	const now = Math.floor(Date.now() / 1000);
	const busy = scene === 'busy';
	const fresh = scene === 'new';
	const firstSteps = fresh
		? { box: false, grimm: false, dungeon: false, mission: false }
		: scene === 'steps'
			? { box: true, grimm: true, dungeon: false, mission: false }
			: null;

	let last = $state('');
	const go = (t: HomeTarget) => (last = JSON.stringify(t));
</script>

{#if dev}
	<main>
		<Home
			name="Ruby"
			card={scene === 'nocard' || fresh
				? null
				: { id: 'c1', cardType: 'ruby', name: 'Ruby Rose', level: 42 }}
			loaded={true}
			arena={busy
				? { id: 'a1', boss: 'nevermore', bossName: 'Nevermore', endsAt: now + 540 }
				: null}
			nextAt={busy ? null : now + 3900}
			dungeon={busy ? { id: 'r1' } : null}
			duel={busy ? { id: 'd1' } : null}
			grimm={busy ? { id: 'g1' } : null}
			grimmRewardsLeft={busy ? 3 : 0}
			channelDuels={busy
				? [
						{ id: 'd1', names: ['Ruby', 'Weiss'], turn: 4 },
						{ id: 'd2', names: ['Yang', 'Blake'], turn: 7 }
					]
				: []}
			boxes={busy ? 5 : fresh ? 1 : 0}
			dungeonsLeft={busy ? 0 : 2}
			expeditions={busy
				? [{ title: 'Search & Rescue', name: 'Weiss Schnee', endsAt: now + 1500 }]
				: []}
			{firstSteps}
			onGo={go}
		/>
		{#if last}<p class="last">{last}</p>{/if}
	</main>
{/if}

<style>
	main {
		position: fixed;
		inset: 0;
		display: grid;
		place-items: center;
		padding: 16px;
		background: radial-gradient(ellipse at 50% 30%, var(--ra-canvas-2) 0%, var(--ra-canvas-0) 70%);
		color: var(--ra-ink-hi);
		font-family: var(--ra-font-body);
		overflow: hidden;
	}
	@media (max-height: 520px), (pointer: coarse) {
		main {
			padding-top: max(100px, calc(env(safe-area-inset-top) + 8px));
		}
	}

	.last {
		position: fixed;
		bottom: 8px;
		left: 8px;
		margin: 0;
		font-size: 12px;
		color: var(--ra-ink-lo);
	}
</style>

<script lang="ts">
	// Dev-only: shows the Activity's welcome screen with a fake Begin, so it
	// can be seen without Discord or a database. Renders nothing in a
	// production build.
	import Welcome from '../../../lib/activity/Welcome.svelte';

	const dev = import.meta.env.DEV;

	// ?scene=veteran answers Begin with a welcome-back pack; ?scene=fail
	// makes Begin fail; the default is a plain start.
	const scene = dev ? (new URLSearchParams(location.search).get('scene') ?? '') : '';

	let done = $state<'' | 'boxes' | 'home'>('');

	async function begin(): Promise<string> {
		await new Promise((r) => setTimeout(r, 600));
		if (scene === 'fail') throw new Error('the preview fails on purpose');
		if (scene === 'veteran') {
			return [
				"Welcome back, hunter. You played RWBY Adventures before: here's a 🎖️ Veteran badge and a pack to start again.",
				'**5 rare boxes**, **10 classic boxes** and **5000Ⱡ**',
				"Your Ruby's been waiting for you: here's a Team RWBY box."
			].join('\n');
		}
		return '';
	}
</script>

{#if dev}
	<main>
		{#if done}
			<p>
				Begin finished: the Activity would open {done === 'home' ? 'Home' : 'the boxes screen'} now.
			</p>
		{:else}
			<Welcome onBegin={begin} onDone={(to) => (done = to)} />
		{/if}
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
</style>

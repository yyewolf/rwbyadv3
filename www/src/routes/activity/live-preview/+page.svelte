<script lang="ts">
	// Dev-only: the arena and the dungeon, played for real without a bot, a
	// database or Discord. Two terminals:
	//
	//   LIVE_PREVIEW=:8099 go test ./internal/live -run TestPreviewServer -timeout 0
	//   LIVE_PREVIEW=http://localhost:8099 npm run dev -w www
	//
	// ?mode=arena|dungeon picks the fight, ?card=<id> who plays it, and
	// ?lag=60&jitter=20 holds every message back that many milliseconds each
	// way. Renders nothing in a production build.
	import { onMount } from 'svelte';
	import Arena from '../../../lib/arena/Arena.svelte';
	import Dungeon from '../../../lib/dungeon/Dungeon.svelte';
	import type { ActivitySession } from '../../../lib/activity/discord';

	const dev = import.meta.env.DEV;
	const q = new URLSearchParams(dev ? location.search : '');
	const mode = q.get('mode') === 'dungeon' ? 'dungeon' : 'arena';
	const lag = Number(q.get('lag') ?? 0);
	const jitter = Number(q.get('jitter') ?? 0);
	const session = {
		// The preview server signs anyone in as the card they ask for.
		session: q.get('card') ?? 'ruby',
		instanceId: 'preview',
		sdk: null
	} as unknown as ActivitySession;

	let ready = $state(false);

	/** A socket on a slow line: late, but in order. */
	function slow(Socket: typeof WebSocket): typeof WebSocket {
		const line = () => {
			let free = 0;
			return (deliver: () => void) => {
				free = Math.max(free, performance.now() + lag + Math.random() * jitter);
				setTimeout(deliver, free - performance.now());
			};
		};
		return class extends Socket {
			#up = line();
			#down = line();
			override send(data: string) {
				this.#up(() => this.readyState === Socket.OPEN && super.send(data));
			}
			override set onmessage(fn: ((e: MessageEvent) => void) | null) {
				super.onmessage = fn && ((e: MessageEvent) => this.#down(() => fn(e)));
			}
		};
	}

	onMount(() => {
		if (!dev) return;
		const real = window.WebSocket;
		if (lag || jitter) window.WebSocket = slow(real);
		ready = true;
		return () => {
			window.WebSocket = real;
		};
	});
</script>

{#if dev && ready}
	{#if mode === 'dungeon'}
		<Dungeon {session} mode="dungeon-practice" onLeave={() => location.reload()} />
	{:else}
		<Arena {session} mode="practice" onLeave={() => location.reload()} />
	{/if}
{/if}

<script lang="ts">
	import { onMount } from 'svelte';
	import {
		connectActivity,
		OutsideDiscordError,
		NoPlayerError,
		type ActivitySession
	} from '../../lib/activity/discord';
	import Arena from '../../lib/arena/Arena.svelte';
	import Dungeon from '../../lib/dungeon/Dungeon.svelte';

	type Me = {
		id: string;
		name: string;
		selectedCard: { id: string; cardType: string; name: string; level: number } | null;
	};

	// GET /apis/arena/state: the guild's active arena (null when none is
	// running) and when the next one may appear, in unix seconds — plus the
	// player's active dungeon run (null when they have none) and the dungeon
	// uses they have left.
	type ArenaInfo = { id: string; boss: string; bossName: string; endsAt: number };
	type DungeonInfo = { id: string; left: number };
	type ArenaStateResponse = {
		arena: ArenaInfo | null;
		nextAt: number | null;
		dungeon: DungeonInfo | null;
		dungeonsLeft: number;
	};

	// Which view the page shows once the player is logged in: the live
	// arena, the practice room, a dungeon (practice or the player's run),
	// the no-arena lobby or a foreign session.
	type View = 'lobby' | 'arena' | 'practice' | 'dungeon' | 'foreign';

	let session = $state<ActivitySession | null>(null);
	let me = $state<Me | null>(null);
	let error = $state<'outside' | 'no_player' | 'failed' | null>(null);
	let view = $state<View>('lobby');
	let nextAt = $state<number | null>(null);
	let dungeonsLeft = $state(0);
	// dungeon plays the player's real run; dungeon-practice the lobby's.
	let dungeonMode = $state<'dungeon' | 'dungeon-practice'>('dungeon-practice');

	onMount(async () => {
		try {
			session = await connectActivity();
		} catch (e) {
			if (e instanceof OutsideDiscordError) {
				error = 'outside';
			} else if (e instanceof NoPlayerError) {
				error = 'no_player';
			} else {
				console.error('the Activity login failed', e);
				error = 'failed';
			}
			return;
		}

		// The Activity's API answers plain JSON, not the site's envelope.
		const res = await fetch('/apis/activity/me', {
			headers: { Authorization: `Bearer ${session.session}` }
		});
		if (!res.ok) {
			console.error('the Activity could not read the player', res.status);
			error = 'failed';
			return;
		}
		const player = (await res.json()) as Me;
		me = player;
		if (!player.selectedCard) return;

		await loadArenaState();
	});

	async function loadArenaState(): Promise<void> {
		if (!session) return;
		const q = new URLSearchParams({ session: session.session, instance: session.instanceId });
		const res = await fetch(`/apis/arena/state?${q}`, {
			headers: { Authorization: `Bearer ${session.session}` }
		});
		if (res.status === 403) {
			view = 'foreign';
			return;
		}
		if (!res.ok) {
			console.error('the arena state failed', res.status);
			error = 'failed';
			return;
		}
		const data = (await res.json()) as ArenaStateResponse;
		nextAt = data.nextAt;
		dungeonsLeft = data.dungeonsLeft;
		// An active run outranks the guild's arena: it is what /dungeons
		// enter launched this Activity for.
		if (data.dungeon) {
			dungeonMode = 'dungeon';
			view = 'dungeon';
			return;
		}
		view = data.arena ? 'arena' : 'lobby';
	}

	/** Leave the fight: back to the lobby, refreshed from the server. */
	function leaveArena(): void {
		view = 'lobby';
		nextAt = null;
		loadArenaState();
	}

	/** Leave the dungeon practice: the same lobby, refreshed from the server. */
	function leaveDungeon(): void {
		view = 'lobby';
		nextAt = null;
		loadArenaState();
	}

	function relTime(unix: number): string {
		const s = Math.max(0, Math.round(unix - Date.now() / 1000));
		if (s < 60) return `in ${s} s`;
		const m = Math.ceil(s / 60);
		if (m < 60) return `in ${m} min`;
		const h = Math.floor(m / 60);
		const rem = m % 60;
		return rem ? `in ${h} h ${rem} min` : `in ${h} h`;
	}
</script>

<svelte:head>
	<title>Activity · RWBY Adventures</title>
	<meta
		name="viewport"
		content="width=device-width, initial-scale=1, maximum-scale=1, user-scalable=no"
	/>
</svelte:head>

<main>
	{#if error === 'outside'}
		<div class="box">
			<h1>Open this from Discord</h1>
			<p>This arena runs inside a Discord channel. Launch it from Discord to play.</p>
		</div>
	{:else if error === 'no_player'}
		<div class="box">
			<h1>Play the bot once first</h1>
			<p>
				No player is linked to your Discord account yet. Open the bot in Discord, then reopen this
				Activity.
			</p>
		</div>
	{:else if error === 'failed'}
		<div class="box">
			<h1>The arena did not open</h1>
			<p>Close this Activity and open it again.</p>
		</div>
	{:else if !session || !me}
		<div class="box">
			<h1>Connecting…</h1>
			<p>Signing you in with Discord.</p>
		</div>
	{:else if me.selectedCard}
		{#if view === 'arena'}
			<Arena session={session!} mode="arena" onLeave={leaveArena} />
		{:else if view === 'practice'}
			<Arena session={session!} mode="practice" onLeave={leaveArena} />
		{:else if view === 'dungeon'}
			<Dungeon session={session!} mode={dungeonMode} onLeave={leaveDungeon} />
		{:else if view === 'foreign'}
			<div class="box">
				<h1>This Activity session is not yours</h1>
				<p>Relaunch it from Discord.</p>
			</div>
		{:else}
			<div class="box">
				<h1>No arena is running here.</h1>
				{#if nextAt !== null}
					<p>The next one can appear {relTime(nextAt)}.</p>
				{/if}
				<div class="ctas">
					<button type="button" class="cta" onclick={() => (view = 'practice')}>Practice</button>
					<button
						type="button"
						class="cta dungeon"
						onclick={() => {
							dungeonMode = 'dungeon-practice';
							view = 'dungeon';
						}}
					>
						Dungeon practice
					</button>
				</div>
				<p class="dungeons">Dungeons: {dungeonsLeft} left — use /dungeons enter</p>
			</div>
		{/if}
	{:else}
		<div class="box">
			<h1>Hello {me.name}</h1>
			<p>Select a card with /select first, then reopen this Activity.</p>
		</div>
	{/if}
</main>

<style>
	main {
		position: fixed;
		inset: 0;
		display: grid;
		place-items: center;
		padding: 16px;
		background: radial-gradient(ellipse at 50% 30%, #2a1840 0%, #0d0a14 70%);
		color: #ece6f7;
		font-family: 'Pixelify Sans', system-ui, sans-serif;
		overflow: hidden;
	}

	.box {
		width: min(420px, 100%);
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 10px;
		text-align: center;
		background: rgb(22 16 34 / 0.88);
		border: 2px solid #3b2d55;
		border-radius: 10px;
		padding: 22px;
	}

	h1 {
		margin: 0;
		font-size: 26px;
		letter-spacing: 1px;
	}

	p {
		margin: 0;
		color: #a99cc2;
		line-height: 1.5;
	}

	.cta {
		margin-top: 8px;
		font: inherit;
		font-size: 18px;
		padding: 10px 28px;
		border: 2px solid #c78bff;
		border-radius: 8px;
		background: #241536;
		color: #ece6f7;
		cursor: pointer;
	}

	.cta:hover {
		background: #32204a;
	}

	.ctas {
		margin-top: 8px;
		display: flex;
		gap: 10px;
		flex-wrap: wrap;
		justify-content: center;
	}

	.dungeons {
		margin-top: 4px;
		font-size: 14px;
		color: #f2c14e;
	}

	.cta.dungeon {
		border-color: #f2c14e;
		color: #f2c14e;
	}

	.cta.dungeon:hover {
		background: #2d2413;
	}
</style>

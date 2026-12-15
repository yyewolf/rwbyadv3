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
	import Duel from '../../lib/duel/Duel.svelte';
	import Trades from '../../lib/trade/Trades.svelte';
	import Boxes from '../../lib/boxes/Boxes.svelte';
	import Settings from '../../lib/settings/Settings.svelte';
	import { takeIntent } from '../../lib/trade/api';
	import { landingTarget } from '../../lib/trade/offer';
	import { takeLanding } from '../../lib/boxes/api';
	import { takeGameLaunch, launchView } from '../../lib/activity/launch';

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
	// The player's own open duel, and the duels running in this Activity's channel.
	type ChannelDuel = { id: string; names: [string, string]; turn: number };
	type ArenaStateResponse = {
		arena: ArenaInfo | null;
		nextAt: number | null;
		dungeon: DungeonInfo | null;
		dungeonsLeft: number;
		duel: { id: string } | null;
		channelDuels: ChannelDuel[];
	};

	// Which view the page shows once the player is logged in: the live
	// arena, the practice room, a dungeon (practice or the player's run), a duel,
	// the boxes, the settings, the no-arena lobby or a foreign session.
	type View =
		| 'lobby'
		| 'arena'
		| 'practice'
		| 'dungeon'
		| 'duel'
		| 'duels'
		| 'trades'
		| 'boxes'
		| 'settings'
		| 'foreign';

	let session = $state<ActivitySession | null>(null);
	let me = $state<Me | null>(null);
	let error = $state<'outside' | 'no_player' | 'failed' | null>(null);
	let view = $state<View>('lobby');
	let nextAt = $state<number | null>(null);
	let dungeonsLeft = $state(0);
	// dungeon plays the player's real run; dungeon-practice the lobby's.
	// duelId is the duel to spectate; without it the view is the player's own.
	let duelId = $state<string | undefined>(undefined);
	let channelDuels = $state<ChannelDuel[]>([]);
	// Where the player lands when they skip the channel's duels.
	let rest = $state<View>('lobby');
	// The offer or player the trades view opens on; none opens the inbox.
	let tradeId = $state<string | undefined>(undefined);
	let tradeTargetId = $state<string | undefined>(undefined);
	let tradeTargetName = $state<string | undefined>(undefined);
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
		// Trades and boxes do not need a selected card: a player may have traded
		// theirs away, and a box open picks one.
		if (!player.selectedCard) {
			if (await landOnTrade()) return;
			await landOnBoxes();
			return;
		}

		await loadArenaState();
	});

	/** Open the trades view when a /trade command or an offer DM launched the Activity. */
	async function landOnTrade(): Promise<boolean> {
		if (!session) return false;
		const target = landingTarget(await takeIntent(session.instanceId));
		if (!target) return false;
		tradeId = target.tradeId;
		tradeTargetId = target.targetId;
		tradeTargetName = target.targetName;
		view = 'trades';
		return true;
	}

	/** Open the boxes view when a /open command launched the Activity. */
	async function landOnBoxes(): Promise<boolean> {
		if (!session || !(await takeLanding(session.instanceId))) return false;
		view = 'boxes';
		return true;
	}

	async function loadArenaState(): Promise<void> {
		if (!session) return;
		// A launch lands only in its own instance, so at most one of these
		// answers; both come ahead of the player's duel and everything else.
		if (await landOnTrade()) return;
		if (await landOnBoxes()) return;
		// A dungeon, duel or arena launch names its game: it opens that one,
		// ahead of the order below.
		const launch = await takeGameLaunch(session.session, session.instanceId);
		const q = new URLSearchParams({ session: session.session, instance: session.instanceId });
		if (session.channelId) q.set('channel', session.channelId);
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
		channelDuels = data.channelDuels ?? [];
		switch (launchView(launch, data)) {
			case 'duel':
				duelId = launch!.id;
				view = 'duel';
				return;
			case 'dungeon':
				dungeonMode = 'dungeon';
				view = 'dungeon';
				return;
			case 'arena':
				view = 'arena';
				return;
		}
		// Without a launch, the player's own duel comes first.
		if (data.duel) {
			duelId = undefined;
			view = 'duel';
			return;
		}
		// Then an active run outranks the guild's arena.
		if (data.dungeon) {
			dungeonMode = 'dungeon';
			rest = 'dungeon';
		} else {
			rest = data.arena ? 'arena' : 'lobby';
		}
		// Duels running in the channel come before all of it, one tap from skipped.
		view = channelDuels.length ? 'duels' : rest;
	}

	/** Leave the fight: back to the lobby, refreshed from the server. */
	function leaveArena(): void {
		view = 'lobby';
		nextAt = null;
		loadArenaState();
	}

	/** Leave the duel: the lobby, or the channel's duel list, refreshed from the server. */
	function leaveDuel(): void {
		view = 'lobby';
		duelId = undefined;
		nextAt = null;
		loadArenaState();
	}

	/** Leave the trades: the lobby, refreshed from the server. */
	function leaveTrades(): void {
		view = 'lobby';
		tradeId = undefined;
		tradeTargetId = undefined;
		tradeTargetName = undefined;
		nextAt = null;
		if (me?.selectedCard) loadArenaState();
	}

	/** Leave the boxes: the lobby, refreshed from the server. The player is
	 * read again first: a player without a card gets one selected by their
	 * first open, and the lobby needs it. */
	async function leaveBoxes(): Promise<void> {
		view = 'lobby';
		nextAt = null;
		if (session && !me?.selectedCard) {
			const res = await fetch('/apis/activity/me', {
				headers: { Authorization: `Bearer ${session.session}` }
			});
			if (res.ok) me = (await res.json()) as Me;
		}
		if (me?.selectedCard) loadArenaState();
	}

	/** Leave the dungeon practice: the same lobby, refreshed from the server. */
	function leaveDungeon(): void {
		view = 'lobby';
		nextAt = null;
		loadArenaState();
	}

	/** Leave the settings: back to the lobby; nothing there depends on them. */
	function leaveSettings(): void {
		view = 'lobby';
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
	<title>RWBY Adventures Activity</title>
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
	{:else if view === 'trades'}
		<Trades {tradeId} targetId={tradeTargetId} targetName={tradeTargetName} onLeave={leaveTrades} />
	{:else if view === 'boxes'}
		<Boxes instance={session.instanceId} onLeave={leaveBoxes} />
	{:else if view === 'settings'}
		<Settings instance={session.instanceId} onLeave={leaveSettings} />
	{:else if me.selectedCard}
		{#if view === 'arena'}
			<Arena session={session!} mode="arena" onLeave={leaveArena} />
		{:else if view === 'practice'}
			<Arena session={session!} mode="practice" onLeave={leaveArena} />
		{:else if view === 'dungeon'}
			<Dungeon session={session!} mode={dungeonMode} onLeave={leaveDungeon} />
		{:else if view === 'duel'}
			<Duel session={session!} {duelId} onLeave={leaveDuel} />
		{:else if view === 'foreign'}
			<div class="box">
				<h1>This Activity session is not yours</h1>
				<p>Relaunch it from Discord.</p>
			</div>
		{:else if view === 'duels'}
			<div class="box">
				<h1>Duels in this channel</h1>
				<ul class="duels">
					{#each channelDuels as d (d.id)}
						<li>
							<span>{d.names[0]} vs {d.names[1]} <small>turn {d.turn}</small></span>
							<button
								type="button"
								class="cta"
								onclick={() => {
									duelId = d.id;
									view = 'duel';
								}}
							>
								Watch
							</button>
						</li>
					{/each}
				</ul>
				<button type="button" class="cta" onclick={() => (view = rest)}>Not now</button>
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
					<button
						type="button"
						class="cta"
						onclick={() => {
							tradeId = undefined;
							tradeTargetId = undefined;
							tradeTargetName = undefined;
							view = 'trades';
						}}
					>
						Trades
					</button>
					<button
						type="button"
						class="cta"
						onclick={() => {
							view = 'boxes';
						}}
					>
						Boxes
					</button>
					<button
						type="button"
						class="cta"
						onclick={() => {
							view = 'settings';
						}}
					>
						Settings
					</button>
				</div>
				<p class="dungeons">Dungeons: {dungeonsLeft} left. Use /dungeons enter.</p>
			</div>
		{/if}
	{:else}
		<div class="box">
			<h1>Hello {me.name}</h1>
			<p>Select a card with /select first, then reopen this Activity.</p>
			<button
				type="button"
				class="cta"
				onclick={() => {
					view = 'settings';
				}}
			>
				Settings
			</button>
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
		background: radial-gradient(ellipse at 50% 30%, var(--ra-canvas-2) 0%, var(--ra-canvas-0) 70%);
		color: var(--ra-ink-hi);
		font-family: var(--ra-font-body);
		overflow: hidden;
	}

	.box {
		width: min(420px, 100%);
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 10px;
		text-align: center;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 22px;
	}

	h1 {
		margin: 0;
		font-family: var(--ra-font-display);
		font-size: 26px;
		letter-spacing: 1px;
	}

	p {
		margin: 0;
		color: var(--ra-ink-lo);
		line-height: 1.5;
	}

	.cta {
		margin-top: 8px;
		font: inherit;
		font-size: 18px;
		padding: 10px 28px;
		border: 2px solid var(--ra-torch);
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-2);
		color: var(--ra-ink-hi);
		cursor: pointer;
	}

	.cta:hover {
		background: var(--ra-canvas-3);
	}

	.ctas {
		margin-top: 8px;
		display: flex;
		gap: 10px;
		flex-wrap: wrap;
		justify-content: center;
	}

	.duels {
		list-style: none;
		margin: 0;
		padding: 0;
		width: 100%;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}

	.duels li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		text-align: left;
	}

	.duels .cta {
		margin-top: 0;
		padding: 6px 18px;
	}

	.dungeons {
		margin-top: 4px;
		font-size: 14px;
		color: var(--ra-team-yellow);
	}

	.cta.dungeon {
		border-color: var(--ra-team-yellow);
		color: var(--ra-team-yellow);
	}

	.cta.dungeon:hover {
		background: color-mix(in srgb, var(--ra-torch) 12%, var(--ra-canvas-0));
	}
</style>

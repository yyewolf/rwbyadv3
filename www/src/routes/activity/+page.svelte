<script lang="ts">
	import { onMount } from 'svelte';
	import {
		connectActivity,
		OutsideDiscordError,
		NoPlayerError,
		SuspendedError,
		type ActivitySession,
		type BeginResult
	} from '../../lib/activity/discord';
	import Welcome from '../../lib/activity/Welcome.svelte';
	import Arena from '../../lib/arena/Arena.svelte';
	import Dungeon from '../../lib/dungeon/Dungeon.svelte';
	import Duel from '../../lib/duel/Duel.svelte';
	import Trades from '../../lib/trade/Trades.svelte';
	import Boxes from '../../lib/boxes/Boxes.svelte';
	import Settings from '../../lib/settings/Settings.svelte';
	import Collection from '../../lib/collection/Collection.svelte';
	import Shop from '../../lib/shop/Shop.svelte';
	import Missions from '../../lib/missions/Missions.svelte';
	import Forge from '../../lib/forge/Forge.svelte';
	import { enterDungeon, getMissions, hideFirstSteps, startGrimm } from '../../lib/activity/api';
	import Home, {
		type HomeArena,
		type HomeCard,
		type HomeDuel,
		type HomeExpedition,
		type HomeFirstSteps,
		type HomeTarget
	} from '../../lib/activity/Home.svelte';
	import { takeIntent } from '../../lib/trade/api';
	import { landingTarget } from '../../lib/trade/offer';
	import { getShelf, takeLanding } from '../../lib/boxes/api';
	import { takeGameLaunch, landingView } from '../../lib/activity/launch';

	type Me = {
		id: string;
		name: string;
		selectedCard: HomeCard | null;
		firstSteps: HomeFirstSteps | null;
	};

	// GET /apis/arena/state: the guild's active arena (null when none is
	// running) and when the next one may appear, in unix seconds — plus the
	// player's active dungeon run (null when they have none), the dungeon
	// uses they have left, their own open duel, their active solo Grimm fight
	// with the rewards left for today, and the channel's duels.
	type ArenaStateResponse = {
		arena: HomeArena | null;
		nextAt: number | null;
		dungeon: { id: string; left: number } | null;
		dungeonsLeft: number;
		duel: { id: string } | null;
		grimm: { id: string } | null;
		grimmRewardsLeft: number;
		channelDuels: HomeDuel[];
	};

	// Which screen the page shows once the player is logged in. Every screen's
	// Back lands on Home; only the first load may open a game directly.
	type View =
		| 'home'
		| 'arena'
		| 'practice'
		| 'dungeon'
		| 'duel'
		| 'grimm'
		| 'trades'
		| 'boxes'
		| 'settings'
		| 'collection'
		| 'shop'
		| 'missions'
		| 'upgrade'
		| 'foreign';

	let session = $state<ActivitySession | null>(null);
	let me = $state<Me | null>(null);
	let error = $state<'outside' | 'no_player' | 'suspended' | 'failed' | null>(null);
	// Starts the account of a Discord user without one: the welcome
	// screen's button.
	let beginAccount: (() => Promise<BeginResult>) | null = null;
	let view = $state<View>('home');
	// The last arena state, for Home; null until it first answers.
	let live = $state<ArenaStateResponse | null>(null);
	let boxes = $state<number | null>(null);
	let expeditions = $state<HomeExpedition[]>([]);
	// Why the last start tap (a dungeon run, a Grimm fight) did not start.
	let startError = $state<string | null>(null);
	// duelId is the duel to spectate; without it the view is the player's own.
	let duelId = $state<string | undefined>(undefined);
	// The offer or player the trades view opens on; none opens the inbox.
	let tradeId = $state<string | undefined>(undefined);
	let tradeTargetId = $state<string | undefined>(undefined);
	let tradeTargetName = $state<string | undefined>(undefined);
	// The card the Forge is open on; empty until an upgrade launch or a
	// Collection button opens it.
	let upgradeCardId = $state('');
	// dungeon plays the player's real run; dungeon-practice the lobby's.
	let dungeonMode = $state<'dungeon' | 'dungeon-practice'>('dungeon-practice');

	onMount(async () => {
		try {
			session = await connectActivity();
		} catch (e) {
			if (e instanceof OutsideDiscordError) {
				error = 'outside';
			} else if (e instanceof NoPlayerError) {
				beginAccount = e.begin;
				error = 'no_player';
			} else if (e instanceof SuspendedError) {
				error = 'suspended';
			} else {
				console.error('the Activity login failed', e);
				error = 'failed';
			}
			return;
		}

		if (!(await loadMe())) {
			error = 'failed';
			return;
		}
		await land();
	});

	function authed(): HeadersInit {
		return { Authorization: `Bearer ${session!.session}` };
	}

	/** The welcome's Begin: creates the account, logs in and reads the new
	 * player. Resolves to the veteran welcome-back text, "" for a plain
	 * start. */
	async function begin(): Promise<string> {
		if (!beginAccount) throw new Error('nothing to begin');
		const res = await beginAccount();
		session = res.session;
		if (!(await loadMe())) throw new Error('the new player did not load');
		return res.welcomeBack;
	}

	/** Leaves the welcome: for the starter box, or Home when the player
	 * skipped ahead. */
	function welcomed(to: 'boxes' | 'home'): void {
		error = null;
		view = to;
		refreshHome();
	}

	/** Home's Hide: the list goes for good, on every device. */
	async function hideSteps(): Promise<void> {
		const res = await hideFirstSteps();
		if (res.ok) await loadMe();
	}

	/** Reads the player again; the Activity's API answers plain JSON. */
	async function loadMe(): Promise<boolean> {
		if (!session) return false;
		const res = await fetch('/apis/activity/me', { headers: authed() });
		if (!res.ok) {
			console.error('the Activity could not read the player', res.status);
			return false;
		}
		me = (await res.json()) as Me;
		return true;
	}

	/** Reads the arena state for Home. False when it failed or the session is foreign. */
	async function loadLive(): Promise<ArenaStateResponse | null> {
		if (!session) return null;
		const q = new URLSearchParams({ session: session.session, instance: session.instanceId });
		if (session.channelId) q.set('channel', session.channelId);
		const res = await fetch(`/apis/arena/state?${q}`, { headers: authed() });
		if (res.status === 403) {
			view = 'foreign';
			return null;
		}
		if (!res.ok) {
			console.error('the arena state failed', res.status);
			return null;
		}
		const data = (await res.json()) as ArenaStateResponse;
		data.channelDuels ??= [];
		live = data;
		return data;
	}

	/** Counts the unopened boxes for Home's badge; a failure leaves it blank. */
	async function loadBoxes(): Promise<void> {
		const res = await getShelf();
		boxes = res.ok ? res.data.rows.reduce((n, r) => n + r.count, 0) : null;
	}

	/** The first load: a launch opens its screen, else the player's own duel,
	 * else Home. */
	async function land(): Promise<void> {
		if (!session) return;
		// A launch lands only in its own instance, so at most one of these
		// answers; both come ahead of the player's duel and everything else.
		const target = landingTarget(await takeIntent(session.instanceId));
		if (target) {
			openTrades(target.tradeId, target.targetId, target.targetName);
			refreshHome();
			return;
		}
		if (await takeLanding(session.instanceId)) {
			view = 'boxes';
			refreshHome();
			return;
		}
		const launch = await takeGameLaunch(session.session, session.instanceId);
		const [data] = await Promise.all([loadLive(), loadBoxes(), loadExpeditions()]);
		if (!data) {
			if (view !== 'foreign') error = 'failed';
			return;
		}
		switch (landingView(launch, data)) {
			case 'duel':
				duelId = launch?.kind === 'duel' ? launch.id : undefined;
				view = 'duel';
				return;
			case 'dungeon':
				dungeonMode = 'dungeon';
				view = 'dungeon';
				return;
			case 'grimm':
				view = 'grimm';
				return;
			case 'arena':
				view = me?.selectedCard ? 'arena' : 'home';
				return;
			case 'upgrade':
				upgradeCardId = launch?.kind === 'upgrade' ? launch.id : '';
				if (upgradeCardId) view = 'upgrade';
				else view = 'home';
				return;
			case 'home':
				view = 'home';
		}
	}

	/** The cards out on missions and hunts, for Home; a failure shows none. */
	async function loadExpeditions(): Promise<void> {
		const res = await getMissions();
		expeditions = res.ok
			? res.data.expeditions.map((e) => ({ title: e.title, name: e.card.name, endsAt: e.endsAt }))
			: [];
	}

	/** Refreshes what Home shows, without moving the player. */
	function refreshHome(): void {
		loadLive();
		loadBoxes();
		loadExpeditions();
	}

	/** Starts the player's real run here, then plays it. */
	async function startRun(): Promise<void> {
		if (!session) return;
		startError = null;
		const res = await enterDungeon(session.instanceId, session.channelId);
		if (!res.ok) {
			startError = res.error;
			return;
		}
		dungeonMode = 'dungeon';
		view = 'dungeon';
	}

	/** Starts the player's solo Grimm fight here, then plays it. */
	async function startGrimmFight(): Promise<void> {
		if (!session) return;
		startError = null;
		const res = await startGrimm(session.instanceId);
		if (!res.ok) {
			startError = res.error;
			return;
		}
		view = 'grimm';
	}

	/** Every screen's Back: Home, refreshed from the server. The player is
	 * read again too: a first box open selects a card. */
	async function goHome(): Promise<void> {
		view = 'home';
		startError = null;
		duelId = undefined;
		refreshHome();
		await loadMe();
	}

	function openTrades(id?: string, targetId?: string, targetName?: string): void {
		tradeId = id;
		tradeTargetId = targetId;
		tradeTargetName = targetName;
		view = 'trades';
	}

	/** Opens the Forge on a card, from a Collection button or from the Forge
	 * itself when the open session turns out to be on another card. */
	function openForge(cardId: string): void {
		upgradeCardId = cardId;
		view = 'upgrade';
	}

	function go(target: HomeTarget): void {
		switch (target.kind) {
			case 'dungeon':
			case 'dungeon-practice':
				dungeonMode = target.kind;
				view = 'dungeon';
				return;
			case 'duel':
				duelId = target.id;
				view = 'duel';
				return;
			case 'grimm':
				view = 'grimm';
				return;
			case 'dungeon-run':
				startRun();
				return;
			case 'grimm-start':
				startGrimmFight();
				return;
			case 'trades':
				openTrades();
				return;
			default:
				view = target.kind;
		}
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
		<Welcome onBegin={begin} onDone={welcomed} />
	{:else if error === 'suspended'}
		<div class="box">
			<h1>Your account is suspended</h1>
			<p>If you think this is a mistake, ask on the support server.</p>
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
	{:else if view === 'foreign'}
		<div class="box">
			<h1>This Activity session is not yours</h1>
			<p>Relaunch it from Discord.</p>
		</div>
	{:else if view === 'trades'}
		<Trades {tradeId} targetId={tradeTargetId} targetName={tradeTargetName} onLeave={goHome} />
	{:else if view === 'boxes'}
		<Boxes instance={session.instanceId} onLeave={goHome} />
	{:else if view === 'settings'}
		<Settings instance={session.instanceId} onLeave={goHome} />
	{:else if view === 'collection'}
		<Collection
			onLeave={goHome}
			onSelected={loadMe}
			onUpgrade={openForge}
			onOpenBoxes={() => (view = 'boxes')}
		/>
	{:else if view === 'shop'}
		<Shop onLeave={goHome} onOpenBoxes={() => (view = 'boxes')} />
	{:else if view === 'missions'}
		<Missions onLeave={goHome} />
	{:else if view === 'upgrade' && upgradeCardId}
		<Forge cardId={upgradeCardId} onLeave={goHome} onOpenCard={(id) => (upgradeCardId = id)} />
	{:else if view === 'dungeon'}
		<Dungeon {session} mode={dungeonMode} onLeave={goHome} />
	{:else if view === 'duel'}
		<Duel {session} {duelId} onLeave={goHome} />
	{:else if view === 'grimm'}
		<Duel {session} kind="grimm" onLeave={goHome} />
	{:else if (view === 'arena' || view === 'practice') && me.selectedCard}
		<Arena {session} mode={view} onLeave={goHome} />
	{:else}
		<Home
			name={me.name}
			card={me.selectedCard}
			loaded={live !== null}
			arena={live?.arena ?? null}
			nextAt={live?.nextAt ?? null}
			dungeon={live?.dungeon ?? null}
			duel={live?.duel ?? null}
			grimm={live?.grimm ?? null}
			grimmRewardsLeft={live?.grimmRewardsLeft ?? 0}
			channelDuels={live?.channelDuels ?? []}
			{boxes}
			dungeonsLeft={live?.dungeonsLeft ?? 0}
			{expeditions}
			firstSteps={me.firstSteps}
			onHideSteps={hideSteps}
			{startError}
			onGo={go}
		/>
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

	/* Discord's own bar lies over the top of the Activity on phones: the menu
	   screens start under it, like the arena and dungeon HUDs. */
	@media (max-height: 520px), (pointer: coarse) {
		main {
			padding-top: max(100px, calc(env(safe-area-inset-top) + 8px));
		}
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
</style>

<script lang="ts">
	// Dev-only: the Forge with a fake server so the animations can be watched
	// and screenshotted without a bot, a database or Discord. Renders nothing
	// in a production build. ?scene=fresh|session|maxed|other|tutorial picks
	// the state: a fresh card, an open session on it, a maxed card, a session
	// open on another card, or the fresh card with the tutorial forced on (the
	// seen flag is cleared) for screenshots. ?scene=buff|buffshort|buffmax
	// set the Dust panel up: a buffed card with Dust to spare, one short of
	// the price, and one at the buff cap.
	import Forge from '../../../lib/forge/Forge.svelte';
	import { COACH_KEY, markSeen } from '#lib/forge/coach.js';

	const dev = import.meta.env.DEV;
	const scene = dev ? (new URLSearchParams(location.search).get('scene') ?? '') : '';
	if (scene === 'tutorial') {
		try {
			localStorage.removeItem(COACH_KEY);
		} catch {
			// Blocked storage: the tutorial shows on its own then anyway.
		}
	} else {
		// The other scenes are for checking the screen, not the tutorial: keep
		// the coach from covering the panel on a fresh device.
		markSeen();
	}

	type Stats = {
		health: number;
		aura: number;
		armor: number;
		damage: number;
		healing: number;
		speed: number;
	};

	type FakeSession = {
		id: string;
		cardId: string;
		cardName: string;
		startEv: number;
		unbanked: number;
		pushes: number;
		nextOdds: number;
		fee: number;
		expiresAt: string;
	};

	const stats: Stats = { health: 412, aura: 100, armor: 50, damage: 88, healing: 10, speed: 60 };

	// The buffs rulebook's multipliers, roughly: health and damage scale by
	// 3^(b/7), aura, healing and armor slower, so the panel's promise reads
	// like the server's.
	const BUFF_COSTS = [3, 6, 10];
	function buffedStats(s: Stats, buffs: number): Stats {
		return {
			health: Math.round(s.health * Math.pow(3, buffs / 7)),
			damage: Math.round(s.damage * Math.pow(3, buffs / 7)),
			aura: Math.round(s.aura * Math.pow(3, buffs / 9)),
			healing: Math.round(s.healing * Math.pow(3, buffs / 10)),
			armor: Math.round(s.armor * Math.pow(3, buffs / 14)),
			speed: s.speed
		};
	}

	const cardOf = (id: string, ev: number, name = 'Ruby Rose', buffs = 0) => ({
		id,
		number: 1,
		cardType: 'ruby',
		name,
		rarity: 2,
		level: 42,
		xp: 1200,
		xpNext: 2000,
		iv: 76.2,
		ev,
		buffs,
		grimm: false,
		favorite: false,
		categories: ['Team RWBY'],
		stats: buffedStats(stats, buffs)
	});

	// The fake server's two cards, the one open session and the Dust wallet.
	const sim: {
		cards: Record<string, ReturnType<typeof cardOf>>;
		liens: number;
		dust: number;
		session: FakeSession | null;
	} = {
		cards: {
			c1: cardOf(
				'c1',
				scene === 'fresh' || scene === 'tutorial' ? 0 : scene === 'maxed' ? 15 : 6.2,
				'Ruby Rose',
				scene === 'buff' || scene === 'buffshort' ? 1 : scene === 'buffmax' ? 3 : 0
			)
		},
		liens: 12400,
		dust: scene === 'buff' ? 10 : scene === 'buffshort' ? 2 : scene === 'buffmax' ? 5 : 7,
		session: null
	};
	if (scene === 'session' || scene === 'other') {
		const other = scene === 'other';
		sim.cards.c2 = cardOf('c2', 1.1, 'Weiss Schnee');
		sim.session = {
			id: 's1',
			cardId: other ? 'c2' : 'c1',
			cardName: other ? 'Weiss Schnee' : 'Ruby Rose',
			startEv: other ? 1.1 : 6.2,
			unbanked: other ? 0.5 : 2.31,
			pushes: other ? 1 : 3,
			nextOdds: 0.19,
			fee: 12200,
			expiresAt: new Date(Date.now() + 9 * 60_000 + 12_000).toISOString()
		};
	}

	const feeOf = (ev: number) => Math.round((5000 * Math.pow(1.12, ev)) / 10) * 10;
	const banked: Stats = { ...stats, health: 421, damage: 90 };

	function stateFor(id: string) {
		const card = sim.cards[id] ?? sim.cards.c1;
		const own = sim.session?.cardId === id;
		const fee = feeOf(card.ev);
		const atCap = card.buffs >= BUFF_COSTS.length;
		return {
			card,
			evCenti: Math.round(card.ev * 100),
			cap: 15,
			fee,
			firstOdds: 0.55 * Math.max(0.03, 1 - 0.04 * card.ev),
			liens: sim.liens,
			refusal: card.ev >= 15 ? 'This card is maxed.' : sim.liens < fee ? 'Not enough liens.' : null,
			buffs: card.buffs,
			maxBuffs: BUFF_COSTS.length,
			buffCost: atCap ? null : BUFF_COSTS[card.buffs],
			dust: sim.dust,
			statsBuffed: atCap ? null : buffedStats(stats, card.buffs + 1),
			statsNow: card.stats,
			statsBanked: own ? banked : null,
			session: sim.session
		};
	}

	const json = (body: unknown, status = 200) =>
		new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
	const refuse = (message: string) =>
		json({ meta: { success: false }, data: null, error: { code: 'CONFLICT', message } }, 409);

	// Answers the Forge's calls from the sim: a start opens a session, a push
	// rolls the mock odds, a bank applies the pile.
	const realFetch = window.fetch;
	window.fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
		const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
		if (!url.startsWith('/apis/activity/upgrade')) return realFetch(input, init);
		await new Promise((r) => setTimeout(r, 300));
		if (url.endsWith('/start')) {
			const id = url.split('/')[4] ?? 'c1';
			const card = sim.cards[id] ?? sim.cards.c1;
			if (card.ev >= 15) return refuse('This card is maxed.');
			if (sim.session) return refuse('Finish your current upgrade first.');
			const fee = feeOf(card.ev);
			if (sim.liens < fee) return refuse('Not enough liens.');
			sim.liens -= fee;
			sim.session = {
				id: 's9',
				cardId: id,
				cardName: card.name,
				startEv: card.ev,
				unbanked: 0,
				pushes: 0,
				nextOdds: 0.55 * (1 - 0.04 * card.ev),
				fee,
				expiresAt: new Date(Date.now() + 600_000).toISOString()
			};
			return json(stateFor(id));
		}
		if (url.endsWith('/push')) {
			const s = sim.session;
			if (!s) return refuse('This upgrade is over.');
			const card = sim.cards[s.cardId];
			const ev = card.ev + s.unbanked;
			const chance = 0.55 * Math.pow(0.7, s.pushes) * Math.max(0.03, 1 - 0.04 * ev);
			if (Math.random() >= chance) {
				const lost = s.unbanked;
				sim.session = null;
				return json({
					step: 'miss',
					gained: 0,
					big: false,
					lost,
					banked: 0,
					state: stateFor(s.cardId)
				});
			}
			const falloff = Math.max(0.2, 1 - ev / 20);
			const gained = Math.max(0.01, Math.round((0.5 + Math.random() * 1.5) * falloff * 100) / 100);
			const big = 0.5 + Math.random() * 1.5 >= 1.625;
			if (card.ev + s.unbanked + gained >= 15) {
				const bankedPile = +(15 - card.ev).toFixed(2);
				card.ev = 15;
				sim.session = null;
				return json({
					step: 'capped',
					gained,
					big,
					lost: 0,
					banked: bankedPile,
					state: stateFor(s.cardId)
				});
			}
			s.unbanked = +(s.unbanked + gained).toFixed(2);
			s.pushes++;
			s.nextOdds =
				0.55 * Math.pow(0.7, s.pushes) * Math.max(0.03, 1 - 0.04 * (card.ev + s.unbanked));
			return json({ step: 'hit', gained, big, lost: 0, banked: 0, state: stateFor(s.cardId) });
		}
		if (url.endsWith('/bank')) {
			const s = sim.session;
			if (!s) return refuse('This upgrade is over.');
			const card = sim.cards[s.cardId];
			const bankedPile = s.unbanked;
			card.ev = Math.min(15, +(card.ev + bankedPile).toFixed(2));
			sim.session = null;
			return json({ banked: bankedPile, state: stateFor(s.cardId) });
		}
		if (url.endsWith('/buff')) {
			// The Dust panel's purchase: same refusals as the real endpoint, in
			// the same order (cap, then a stale confirm, then the balance).
			const id = url.split('/')[4] ?? 'c1';
			const card = sim.cards[id] ?? sim.cards.c1;
			const body = init?.body ? (JSON.parse(String(init.body)) as { expectedBuffs?: number }) : {};
			if (card.buffs >= BUFF_COSTS.length) return refuse('This card is fully buffed.');
			if (body.expectedBuffs !== card.buffs) {
				return refuse('This card changed, look again before buffing.');
			}
			const cost = BUFF_COSTS[card.buffs];
			if (sim.dust < cost) return refuse("You don't have enough Dust crystals.");
			sim.dust -= cost;
			card.buffs++;
			card.stats = buffedStats(stats, card.buffs);
			return json(stateFor(id));
		}
		const id = url.split('/')[4] ?? 'c1';
		return json(stateFor(id));
	};

	// Go to it swaps the Forge onto the session's card, like the Activity does.
	let current = $state('c1');
	let last = $state('');
</script>

{#if dev}
	<main>
		{#key current}
			<Forge
				cardId={current}
				onLeave={() => (last = 'leave')}
				onOpenCard={(id) => (current = id)}
			/>
		{/key}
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

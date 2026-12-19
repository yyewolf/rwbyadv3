<script lang="ts">
	// Dev-only: the trade screens over a canned /apis/trades, so they can be seen
	// and screenshotted without a bot, a database or Discord. Renders nothing in
	// a production build. ?s=inbox | live | offer | sent | closed | editor | counter
	import { page } from '$app/state';
	import Trades from '../../../lib/trade/Trades.svelte';
	import type { OfferView, PickerCard, TradeCard } from '../../../lib/trade/types';

	const dev = import.meta.env.DEV;
	const scenario = page.url.searchParams.get('s') ?? 'inbox';
	// Wall clock at setup: the live scene's extra offer arrives after 5 s.
	const started = Date.now();

	const NAMES = [
		'Ruby Rose',
		'Weiss Schnee',
		'Blake Belladonna',
		'Yang Xiao Long',
		'Jaune Arc',
		'Pyrrha Nikos',
		'Nora Valkyrie',
		'Lie Ren',
		'Qrow Branwen',
		'Beowolf',
		'Ursa',
		'Nevermore'
	];
	const mk = (i: number, who: string): PickerCard => ({
		id: `${who}-${i}`,
		card_type: NAMES[i % NAMES.length].split(' ')[0].toLowerCase(),
		level: 5 + ((i * 7) % 60),
		rarity: i % 6,
		individual_value: 20 + ((i * 13) % 80),
		edges: { type: { name: NAMES[i % NAMES.length], categories: [] } },
		available: i % 7 !== 3,
		inOtherOffer: i % 5 === 2
	});
	const mine = Array.from({ length: 14 }, (_, i) => mk(i, 'me'));
	const theirs = Array.from({ length: 12 }, (_, i) => mk(i + 3, 'them'));
	const plain = (c: PickerCard): TradeCard => c;

	const offer = (id: string, o: Partial<OfferView>): OfferView => ({
		id,
		status: 'pending',
		expiresAt: new Date(Date.now() + 6 * 86400000).toISOString(),
		you: 'receiver',
		other: { id: '42', name: 'Weiss' },
		give: [plain(mine[0])],
		get: [plain(theirs[0]), plain(theirs[1])],
		giveLiens: 0,
		getLiens: 250,
		actions: ['accept', 'decline', 'counter'],
		...o
	});
	const offers: Record<string, OfferView> = {
		r1: offer('r1', {}),
		r2: offer('r2', {
			other: { id: '43', name: 'Blake' },
			get: [],
			getLiens: 1200,
			give: [plain(mine[4])]
		}),
		s1: offer('s1', {
			id: 's1',
			you: 'sender',
			actions: ['cancel'],
			giveLiens: 100,
			getLiens: 0,
			give: [plain(mine[2]), plain(mine[5])],
			get: [plain(theirs[4])]
		}),
		h1: offer('h1', { status: 'accepted', actions: [] }),
		h2: offer('h2', {
			status: 'failed',
			actions: [],
			failReason: 'Weiss no longer has one of the cards.'
		}),
		h3: offer('h3', { status: 'expired', actions: [], you: 'sender' }),
		// Only the live scene's inbox answers with it, after a few seconds.
		r3: offer('r3', {
			other: { id: '44', name: 'Yang' },
			give: [plain(mine[7])],
			get: [plain(theirs[5])],
			getLiens: 80
		})
	};

	const json = (data: unknown, status = 200) =>
		new Response(
			JSON.stringify(
				status < 300
					? { meta: { success: true }, data }
					: { meta: { success: false }, data: null, error: data }
			),
			{
				status,
				headers: { 'Content-Type': 'application/json' }
			}
		);

	if (dev && typeof window !== 'undefined') {
		const real = window.fetch.bind(window);
		window.fetch = async (input, init) => {
			const url =
				typeof input === 'string' ? input : input instanceof URL ? input.pathname : input.url;
			const m = url.match(/^\/apis\/trades\/(.*)$/);
			if (!m) return real(input, init);
			const path = m[1];
			await new Promise((r) => setTimeout(r, 120));
			if (path === 'inbox')
				return json({
					received:
						scenario === 'live' && Date.now() - started > 5000
							? [offers.r3, offers.r1, offers.r2]
							: [offers.r1, offers.r2],
					sent: [offers.s1],
					history: [offers.h1, offers.h2, offers.h3],
					liens: 5000
				});
			if (path === 'self/cards') return json(mine);
			if (path.startsWith('cards/')) return json(theirs);
			let o = path.match(/^offer\/([^/]+)$/);
			if (o) return json(offers[o[1]]);
			o = path.match(/^offer\/([^/]+)\/(accept|decline|cancel)$/);
			if (o && o[1] === 'r2') {
				// The loser of a race: the offer was cancelled meanwhile.
				offers.r2 = { ...offers.r2, status: 'cancelled', actions: [] };
				return json({ message: 'This offer is no longer open.' }, 409);
			}
			if (o) {
				const status = { accept: 'accepted', decline: 'declined', cancel: 'cancelled' }[
					o[2] as 'accept'
				];
				return json({ ...offers[o[1]], status: status, actions: [] });
			}
			const sent = JSON.parse(String(init?.body ?? '{}'));
			if (sent.give?.length > 3)
				return json({ message: 'You can offer at most 3 cards in this preview.' }, 400);
			return json(
				offer('new', {
					you: 'sender',
					actions: ['cancel'],
					give: [],
					get: [],
					giveLiens: sent.giveLiens,
					getLiens: sent.getLiens
				})
			);
		};
	}

	const props: Record<
		string,
		{ tradeId?: string; targetId?: string; targetName?: string; pollMs?: number }
	> = {
		inbox: {},
		live: { pollMs: 1500 },
		offer: { tradeId: 'r1' },
		sent: { tradeId: 's1' },
		closed: { tradeId: 'h2' },
		editor: { targetId: '42', targetName: 'Weiss' },
		race: { tradeId: 'r2' }
	};
</script>

{#if dev}
	<main>
		{#key scenario}
			<Trades {...props[scenario] ?? {}} onLeave={() => {}} />
		{/key}
	</main>
{/if}

<style>
	main {
		position: fixed;
		inset: 0;
		display: grid;
		padding: 16px;
		background: radial-gradient(ellipse at 50% 30%, var(--ra-canvas-2) 0%, var(--ra-canvas-0) 70%);
		color: var(--ra-ink-hi);
		font-family: var(--ra-font-body);
		overflow: hidden;
	}
</style>

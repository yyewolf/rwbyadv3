<script lang="ts">
	// Dev-only: the administration panel's write pages over a canned API, so
	// it can be tried without a bot, a database or an admin login. Actions move
	// the canned player. An amount of 13 fails, to see the error.
	// ?page=everyone shows the gift to everyone. Renders nothing in a production build.
	import { Toaster } from '@rwby/design-core';
	import Nav from '#lib/admin/Nav.svelte';
	import { page } from '$app/state';
	import GiveEveryone from '#lib/admin/GiveEveryone.svelte';
	import ManagePlayer from '#lib/admin/ManagePlayer.svelte';

	const dev = import.meta.env.DEV;

	const players = [
		{ id: '220000000000000001', username: 'RubyMain', level: 67, liens: 98200, dust: 3400 },
		{ id: '220000000000000003', username: 'BlakeBell', level: 41, liens: 12500, dust: 890 },
		{ id: '220000000000000101', username: 'FarmBoy01', level: 7, liens: 412, dust: 12 }
	].map((p) => ({
		...p,
		escrow: 0,
		cards: 12,
		createdAt: '2026-12-01T12:00:00Z',
		badges: [] as { id: string; name: string; emoji: string; earnedAt: string }[],
		pack: false,
		account: {
			backpackLevel: 3,
			xpBoostUntil: null as string | null,
			dungeonsLeft: 1,
			maxDungeons: 3,
			today: { duels: 5, grimm: 2, arenas: 1, chat: 40, drops: 3 },
			suspended: false,
			suspendedUntil: null as string | null,
			listings: [
				{
					id: 'l1',
					name: 'Ruby Rose',
					grimm: false,
					rarity: 3,
					level: 24,
					price: 4200,
					endsAt: null
				},
				{ id: 'l2', name: 'Beowolf', grimm: true, rarity: 1, level: 3, price: 999999, endsAt: null }
			],
			auctions: [
				{
					id: 'a1',
					name: 'Weiss Schnee',
					grimm: false,
					rarity: 5,
					level: 60,
					price: 18500,
					endsAt: new Date(Date.now() + 5 * 3_600_000).toISOString()
				}
			]
		},
		shelf: [
			{ type: 'classic', card: '', set: '', amount: 4 },
			{ type: 'special', card: 'ruby', set: '', amount: 1 }
		],
		owned: Array.from({ length: 40 }, (_, i) => ({
			id: `00000000-0000-4000-8000-${String(i).padStart(12, '0')}`,
			type: ['ruby', 'weiss', 'beowolf'][i % 3],
			name: ['Ruby Rose', 'Weiss Schnee', 'Beowolf'][i % 3],
			grimm: i % 3 === 2,
			xp: 40,
			xpThreshold: 5000,
			available: i % 7 !== 3,
			level: 5 + ((i * 7) % 60),
			rarity: i % 6,
			iv: 20.12345 + ((i * 13) % 80),
			ev: i % 4 ? 0 : 2.5,
			buffs: i % 3
		}))
	}));

	const options = {
		cards: [
			{ id: 'blake', name: 'Blake Belladonna', grimm: false },
			{ id: 'ruby', name: 'Ruby Rose', grimm: false },
			{ id: 'ruby/summer', name: 'Ruby Rose Summer Edition', grimm: false },
			{ id: 'weiss', name: 'Weiss Schnee', grimm: false }
		],
		sets: ['Team JNPR', 'Team RWBY'],
		badges: [
			{ id: 'veteran', name: '🎖️ Veteran' },
			{ id: 'developer', name: '🛠️ Developer' }
		],
		maxAmount: 1_000_000_000,
		packSets: ['Team RWBY', 'Team JNPR', 'Team STRQ'],
		maxBoxes: 100,
		maxLevel: 500,
		maxEv: 15,
		maxBuffs: 3,
		maxBackpack: 1000,
		maxBoostHours: 720,
		maxSuspendDays: 365,
		maxGiftAmount: 1_000_000,
		maxGiftBoxes: 10
	};

	const log: Record<string, unknown>[] = [];
	function record(playerId: string, kind: string, data: Record<string, unknown>) {
		log.unshift({
			// Not crypto.randomUUID: it is missing over plain http.
			id: `event-${log.length}`,
			at: new Date().toISOString(),
			kind,
			source: 'admin',
			playerId,
			otherPlayerId: '220000000000000999',
			cardId: '',
			liensDelta: 0,
			dustDelta: 0,
			refId: '',
			data
		});
	}

	function answer(url: URL, init?: RequestInit): [number, unknown] {
		const path = url.pathname;
		if (path === '/apis/admin/options') return [200, options];
		if (path.endsWith('/monitoring/events')) return [200, { items: [...log], nextCursor: '' }];
		if (path.endsWith('/monitoring/players')) {
			const q = (url.searchParams.get('q') ?? '').toLowerCase();
			const items = players.filter((p) => p.username.toLowerCase().includes(q) || p.id === q);
			return [200, { items, nextCursor: '' }];
		}

		if (path === '/apis/admin/card-stats') {
			// Not the game's formula, only numbers that move with the form.
			const n = (key: string) => Number(url.searchParams.get(key));
			const power = (n('level') * (n('iv') + n('ev')) * (1 + n('rarity') + n('buffs'))) / 100;
			const stat = (k: number) => Math.round(50 + power * k);
			const [health, aura, armor, damage, healing] = [18, 10, 8, 9, 11].map(stat);
			return [200, { health, aura, armor, damage, healing, speed: 5 }];
		}

		if (path === '/apis/admin/everyone') {
			if (init?.method !== 'POST') {
				const reached = { '0': 4213, '7': 812, '30': 1954 }[
					url.searchParams.get('activeDays') ?? '0'
				];
				return [200, { id: `gift-${log.length}`, players: reached }];
			}
			const gift = JSON.parse(String(init.body));
			if (gift.amount === 13) return [500, 'Something went wrong, nothing was changed.'];
			record('220000000000000999', 'admin.other', {
				what: 'give_everyone',
				...gift,
				gift: gift.what,
				box: gift.type,
				players: 4213,
				active_days: gift.activeDays
			});
			return [200, 'Giving it to 4213 players. It can take a few minutes.'];
		}

		const [, id, what] = path.match(/\/players\/(\d+)(?:\/(.+))?$/) ?? [];
		const p = players.find((p) => p.id === id);
		if (!p) return [404, 'This player has not started their adventure yet.'];
		if (!what) {
			return [
				200,
				{
					profile: { id: p.id, username: p.username, level: p.level, createdAt: p.createdAt },
					balances: { liens: p.liens, escrow: 0, dust: p.dust },
					badges: [...p.badges]
				}
			];
		}
		if (what === 'account') return [200, structuredClone(p.account)];
		if (init?.method !== 'POST')
			return [200, structuredClone(what === 'boxes' ? p.shelf : p.owned)];

		const body = JSON.parse(String(init.body));
		if (body.amount === 13) return [500, 'Something went wrong, nothing was changed.'];
		const other = (action: string, data = {}) =>
			record(id, 'admin.other', { what: action, ...body, ...data });
		const [verb, cardId, remove] = what.split('/');
		if (verb === 'cards' && cardId) {
			const card = p.owned.find((c) => c.id === cardId)!;
			if (remove) {
				p.owned.splice(p.owned.indexOf(card), 1);
				other('remove_card', card);
				return [200, `Removed ${card.name} from ${p.username}.`];
			}
			const { reason, ...after } = body;
			const before = Object.fromEntries(
				Object.keys(after).map((k) => [k, card[k as keyof typeof card]])
			);
			Object.assign(card, after);
			record(id, 'admin.other', { what: 'edit_card', type: card.type, before, after, reason });
			return [200, `Changed ${p.username}'s ${card.name}.`];
		}

		const acc = p.account;
		if (verb === 'listings' || verb === 'auctions') {
			const sale = acc[verb].find((s) => s.id === cardId)!;
			acc.listings = acc.listings.filter((s) => s.id !== cardId);
			acc.auctions = acc.auctions.filter((s) => s.id !== cardId);
			other(verb === 'listings' ? 'cancel_listing' : 'cancel_auction', {
				type: sale.name,
				price: sale.price,
				refunded: sale.price
			});
			return [200, `Cancelled the sale of ${sale.name}. ${p.username} has the card back.`];
		}

		switch (what) {
			case 'limits/reset':
				acc.today = { duels: 0, grimm: 0, arenas: 0, chat: 0, drops: 0 };
				other('reset_limits');
				break;
			case 'dungeons/refill':
				acc.dungeonsLeft = acc.maxDungeons;
				other('refill_dungeons');
				break;
			case 'backpack':
				other('set_backpack', { before: acc.backpackLevel, after: body.level });
				acc.backpackLevel = body.level;
				break;
			case 'boost':
				acc.xpBoostUntil = body.hours
					? new Date(Date.now() + body.hours * 3_600_000).toISOString()
					: null;
				other('xp_boost');
				break;
			case 'suspend':
				acc.suspended = true;
				acc.suspendedUntil = body.days
					? new Date(Date.now() + body.days * 86_400_000).toISOString()
					: null;
				other('suspend');
				break;
			case 'unsuspend':
				acc.suspended = false;
				other('unsuspend');
				break;
			case 'liens':
				p.liens += body.amount;
				record(id, 'admin.give_liens', body);
				break;
			case 'dust':
				p.dust += body.amount;
				record(id, 'admin.give_dust', body);
				break;
			case 'take/liens':
				p.liens -= body.amount;
				other('take_liens');
				break;
			case 'take/dust':
				p.dust -= body.amount;
				other('take_dust');
				break;
			case 'xp':
				other('give_xp');
				break;
			case 'boxes':
				record(id, 'admin.give_box', { ...body, box: body.type });
				break;
			case 'take/boxes':
				p.shelf.find((b) => b.type === body.type && b.card === body.card)!.amount -= body.amount;
				p.shelf = p.shelf.filter((b) => b.amount > 0);
				other('take_boxes', { box: body.type });
				break;
			case 'badges':
				if (p.badges.some((b) => b.id === body.badge)) {
					return [400, `${p.username} already has this badge.`];
				}
				p.badges.push({ id: body.badge, name: body.badge, emoji: '', earnedAt: '' });
				other('give_badge');
				break;
			case 'take/badges':
				p.badges = p.badges.filter((b) => b.id !== body.badge);
				other('take_badge');
				break;
			case 'veteran-pack':
				if (p.pack && !body.again) return [400, `${p.username} already received the veteran pack.`];
				p.pack = true;
				p.liens += 10_000;
				other('give_veteran_pack', { set: body.set || 'Team RWBY' });
				break;
			case 'cards':
				other('give_card');
				break;
		}
		return [200, `Done for ${p.username}.`];
	}

	if (dev) {
		const real = window.fetch;
		window.fetch = async (input, init) => {
			const url = new URL(input instanceof Request ? input.url : input, location.href);
			if (!url.pathname.startsWith('/apis/admin/')) return real(input, init);
			await new Promise((r) => setTimeout(r, 250));
			const [status, data] = answer(url, init);
			const ok = status === 200;
			// An action answers with the line it did, wrapped like the server's.
			const payload = ok && typeof data === 'string' ? { message: data } : data;
			return Response.json(
				ok
					? { meta: { success: true }, data: payload }
					: { meta: { success: false }, data: null, error: { message: data } },
				{ status }
			);
		};
	}
</script>

{#if dev}
	<Toaster />
	<div class="ra-backdrop font-body flex min-h-screen flex-col md:flex-row">
		<Nav />
		<main class="min-w-0 flex-1 overflow-x-hidden px-4 py-5 md:px-8 md:py-7">
			<p class="mb-3 flex gap-4 text-sm">
				<a class="text-torch-bright hover:underline" href="?">Manage</a>
				<a class="text-torch-bright hover:underline" href="?page=everyone">Give to everyone</a>
			</p>
			{#if page.url.searchParams.get('page') === 'everyone'}
				<GiveEveryone />
			{:else}
				<ManagePlayer />
			{/if}
		</main>
	</div>
{/if}

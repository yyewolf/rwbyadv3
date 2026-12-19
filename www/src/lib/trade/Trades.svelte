<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, Skeleton, Tabs, formatLien } from '@rwby/design-core';
	import { newBadgeLine } from '../badges';
	import type { BadgeView } from '../badges';
	import { createOffer, counterOffer, getInbox, getOffer } from './api';
	import { startPoll } from './poll';
	import { counterDraft, expiresIn, inboxChangeLines } from './offer';
	import { load, play, unlock } from '../sound';
	import OfferViewScreen from './OfferView.svelte';
	import TradeEditor from './TradeEditor.svelte';
	import type { Draft, Inbox, OfferView } from './types';

	type Props = {
		/** Open this offer first. */
		tradeId?: string;
		/** Start a new offer to this player. */
		targetId?: string;
		/** The target's name, for the editor's header. */
		targetName?: string;
		/** The inbox poll interval in ms; the dev preview shortens it. */
		pollMs?: number;
		onLeave: () => void;
	};
	let { tradeId, targetId, targetName, pollMs = 30_000, onLeave }: Props = $props();

	type Screen =
		| { kind: 'inbox' }
		| { kind: 'offer'; offer: OfferView }
		| { kind: 'new'; targetId: string }
		| { kind: 'counter'; offer: OfferView };

	// The props only say where to start.
	// svelte-ignore state_referenced_locally
	let screen = $state<Screen>(targetId ? { kind: 'new', targetId } : { kind: 'inbox' });
	let inbox = $state<Inbox | null>(null);
	let liens = $state<number | undefined>(undefined);
	let tab = $state('received');
	let error = $state('');
	// What a background poll just moved, one line per change; gone once read.
	let nudges = $state<string[]>([]);
	// svelte-ignore state_referenced_locally
	let fromInbox = $state(!tradeId && !targetId);

	async function loadInbox() {
		const res = await getInbox();
		if (res.ok) {
			inbox = res.data;
			liens = res.data.liens;
		} else error = res.error;
	}

	// The background refresh never reports errors and drops answers for a
	// screen the user has left: the old list is better than a wrong one.
	async function pollInbox() {
		const before = inbox;
		const res = await getInbox();
		if (!res.ok || screen.kind !== 'inbox') return;
		inbox = res.data;
		liens = res.data.liens;
		// Only what the other side did nudges; changes the user caused stay quiet.
		nudges = before ? inboxChangeLines(before, res.data) : [];
		if (nudges.length) play('paper-rustle', { gain: 0.6 });
	}

	onMount(() => {
		void (async () => {
			if (tradeId) {
				const res = await getOffer(tradeId);
				if (res.ok) showOffer(res.data);
				else {
					error = res.error;
					fromInbox = true;
				}
			}
			// The inbox also carries the Liens the editors check against.
			await loadInbox();
		})();

		void load('boxes');
		// Browsers only let a page make sound after a gesture.
		const wake = () => unlock();
		window.addEventListener('pointerdown', wake);
		window.addEventListener('keydown', wake);

		// While the inbox is on screen it refreshes itself: a quiet poll, one
		// more when the tab comes back, nothing on the other screens.
		const poll = startPoll(pollInbox, {
			intervalMs: pollMs,
			active: () => screen.kind === 'inbox'
		});
		const onVisible = () => {
			if (!document.hidden) poll.wake();
		};
		document.addEventListener('visibilitychange', onVisible);
		return () => {
			poll.stop();
			document.removeEventListener('visibilitychange', onVisible);
			window.removeEventListener('pointerdown', wake);
			window.removeEventListener('keydown', wake);
		};
	});

	async function toInbox() {
		screen = { kind: 'inbox' };
		fromInbox = true;
		nudges = [];
		await loadInbox();
	}

	// The badges an accept just earned. Cleared whenever another offer
	// screen is entered; only the accept answer carries them.
	let newBadges = $state<BadgeView[]>([]);

	function showOffer(o: OfferView) {
		screen = { kind: 'offer', offer: o };
		newBadges = [];
		nudges = [];
	}

	// A changed offer is the one already open: an accept may carry badges.
	function offerChanged(o: OfferView) {
		screen = { kind: 'offer', offer: o };
		newBadges = o.newBadges ?? [];
	}

	// The inbox is where a closed screen goes back to, unless the Activity opened on this offer alone.
	function back() {
		if (fromInbox) toInbox();
		else onLeave();
	}

	async function send(d: Draft): Promise<string | null> {
		const s = screen;
		const res =
			s.kind === 'counter'
				? await counterOffer(s.offer.id, d)
				: s.kind === 'new'
					? await createOffer(s.targetId, d)
					: null;
		if (!res) return 'Something went wrong. Try again.';
		if (!res.ok) return res.error;
		showOffer(res.data);
		return null;
	}

	let items = $derived([
		{ id: 'received', label: `Received${inbox ? ` (${inbox.received.length})` : ''}` },
		{ id: 'sent', label: `Sent${inbox ? ` (${inbox.sent.length})` : ''}` },
		{ id: 'history', label: 'History' }
	]);
	let list = $derived(inbox ? (inbox[tab as 'received' | 'sent' | 'history'] ?? []) : []);

	function summary(o: OfferView): string {
		const side = (n: number, liens: number) =>
			[n ? `${n} card${n > 1 ? 's' : ''}` : '', liens ? formatLien(liens) : '']
				.filter(Boolean)
				.join(' + ') || 'nothing';
		return `${side(o.give.length, o.giveLiens)} for ${side(o.get.length, o.getLiens)}`;
	}
</script>

<div class="trades">
	{#if screen.kind === 'inbox'}
		<header>
			<h2>Trades</h2>
			<Button variant="ghost" size="sm" onclick={onLeave}>Back</Button>
		</header>
		{#if error}<p class="err" role="alert">{error}</p>{/if}
		{#if nudges.length}
			<div class="nudges" role="status">
				{#each nudges as n (n)}<p>{n}</p>{/each}
			</div>
		{/if}
		<Tabs {items} bind:value={tab} />
		<div class="list">
			{#if !inbox && !error}
				<Skeleton />
			{:else if list.length === 0}
				<p class="empty">
					{tab === 'history' ? 'No closed offers yet.' : 'No open offers. Start one with /trade.'}
				</p>
			{:else}
				<ul>
					{#each list as o (o.id)}
						<li>
							<button type="button" onclick={() => showOffer(o)}>
								<span class="who">{o.you === 'sender' ? 'To' : 'From'} {o.other.name}</span>
								<span class="sum">{summary(o)}</span>
								<span class="chip {o.status}">{o.status}</span>
								{#if o.status === 'pending'}<span class="exp">{expiresIn(o.expiresAt)}</span>{/if}
							</button>
						</li>
					{/each}
				</ul>
			{/if}
		</div>
	{:else if screen.kind === 'offer'}
		<div class="offer">
			{#if newBadges.length}
				<div class="badges" role="status">
					{#each newBadges as b (b.id)}
						<p>{newBadgeLine(b)}</p>
					{/each}
				</div>
			{/if}
			<OfferViewScreen
				offer={screen.offer}
				onChange={offerChanged}
				onCounter={() =>
					screen.kind === 'offer' && (screen = { kind: 'counter', offer: screen.offer })}
				onBack={back}
			/>
		</div>
	{:else if screen.kind === 'counter'}
		{@const o = screen.offer}
		<TradeEditor
			otherId={o.other.id}
			otherName={o.other.name}
			title={`Counter ${o.other.name}'s offer`}
			submitLabel="Send counter"
			initial={counterDraft(o)}
			myLiens={liens}
			onSubmit={send}
			onCancel={() => (screen = { kind: 'offer', offer: o })}
		/>
	{:else}
		<TradeEditor
			otherId={screen.targetId}
			otherName={targetName}
			myLiens={liens}
			title={targetName ? `Trade with ${targetName}` : 'New trade offer'}
			submitLabel="Send offer"
			onSubmit={send}
			onCancel={back}
		/>
	{/if}
</div>

<style>
	.trades {
		width: min(1100px, 100%);
		align-self: stretch;
		justify-self: center;
		display: flex;
		flex-direction: column;
		gap: 10px;
		min-height: 0;
		text-align: left;
	}
	header {
		display: flex;
		align-items: center;
		justify-content: space-between;
	}
	.offer {
		flex: 1;
		min-height: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	/* The offer view fills the rest of the row below the badge lines. */
	.offer :global(.view) {
		height: auto;
		flex: 1;
		min-height: 0;
	}
	.badges {
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.badges p {
		margin: 0;
		font-size: 14px;
		color: var(--ra-ink-hi);
	}
	h2 {
		margin: 0;
		font-size: 22px;
		color: var(--ra-ink-hi);
	}
	/* One quiet line per change a poll caught, gone once read. */
	.nudges {
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.nudges p {
		margin: 0;
		font-size: 14px;
		color: var(--ra-ink-hi);
	}
	.list {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	li button {
		width: 100%;
		display: grid;
		grid-template-columns: 1fr auto auto;
		grid-template-areas: 'who chip exp' 'sum sum sum';
		gap: 2px 10px;
		align-items: center;
		padding: 10px 12px;
		font: inherit;
		text-align: left;
		color: var(--ra-ink);
		background: var(--ra-canvas-2);
		border: 1px solid var(--ra-line);
		border-radius: var(--ra-radius-md);
		cursor: pointer;
	}
	.who {
		grid-area: who;
		color: var(--ra-ink-hi);
	}
	.sum {
		grid-area: sum;
		font-size: 13px;
		color: var(--ra-ink-lo);
	}
	.chip {
		grid-area: chip;
		padding: 1px 10px;
		font-size: 12px;
		border-radius: 999px;
		color: var(--ra-canvas-0);
		background: var(--ra-ink-lo);
	}
	.chip.pending {
		background: var(--ra-torch);
	}
	.chip.accepted {
		background: var(--ra-success);
	}
	.chip.failed,
	.chip.declined {
		background: var(--ra-danger-bright);
	}
	.exp {
		grid-area: exp;
		font-size: 12px;
		color: var(--ra-ink-lo);
	}
	.empty {
		margin: 24px 0;
		text-align: center;
		color: var(--ra-ink-lo);
	}
	.err {
		margin: 0;
		color: var(--ra-danger-bright);
	}
</style>

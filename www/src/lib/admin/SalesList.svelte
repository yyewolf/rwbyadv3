<script lang="ts">
	// What a player has on the market, each sale with a button to call it off.
	import { Button, Input, Modal, tierName } from '@rwby/design-core';
	import { notifySuccess } from '../stores/notificationStore';
	import { fmtWhen } from './events.js';
	import { cancelSale, type Account, type Sale } from './grants.js';

	interface Props {
		playerId: string;
		username: string;
		account: Account;
		/** Called once a sale was cancelled, to read the player again. */
		ondone: () => void;
	}

	let { playerId, username, account, ondone }: Props = $props();

	const groups = $derived([
		{ kind: 'listings' as const, title: 'Listings', sales: account.listings },
		{ kind: 'auctions' as const, title: 'Auctions', sales: account.auctions }
	]);

	let picked = $state<{ kind: 'listings' | 'auctions'; sale: Sale } | null>(null);
	let reason = $state('');
	let sending = $state(false);
	let error = $state<string | null>(null);

	function pick(kind: 'listings' | 'auctions', sale: Sale) {
		picked = { kind, sale };
		reason = '';
		error = null;
	}

	async function cancel(e: SubmitEvent) {
		e.preventDefault();
		if (!picked || sending) return;
		sending = true;
		error = null;
		const res = await cancelSale(playerId, picked.kind, picked.sale.id, reason);
		sending = false;
		if (res.meta?.success !== true) {
			error = res.error?.message ?? 'Nothing was changed.';
			return;
		}
		notifySuccess(res.data.message);
		picked = null;
		ondone();
	}

	const liens = (n: number) => `${n.toLocaleString('en-US')} Ⱡ`;
</script>

{#each groups as group (group.kind)}
	<section class="mb-5 max-w-2xl">
		<h3 class="font-display text-ink-hi text-sm font-bold">{group.title}</h3>
		{#if group.sales.length === 0}
			<p class="text-ink-lo mt-2 text-sm">None.</p>
		{:else}
			<ul class="mt-2">
				{#each group.sales as sale (sale.id)}
					<li
						class="border-line grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 border-t py-2.5 first:border-t-0"
					>
						<div class="min-w-0 text-sm">
							<p class="text-ink-hi truncate">
								{sale.name}
								<span class="text-ink-lo text-xs">
									{tierName(sale.rarity, sale.grimm)}, level {sale.level}
								</span>
							</p>
							<p class="text-ink-lo text-xs">
								{#if sale.endsAt}
									{sale.price ? `highest bid ${liens(sale.price)}` : 'no bid yet'}, ends {fmtWhen(
										sale.endsAt
									)}
								{:else}
									{liens(sale.price)}
								{/if}
							</p>
						</div>
						<Button variant="danger" size="sm" onclick={() => pick(group.kind, sale)}>
							Cancel sale
						</Button>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
{/each}

<Modal open={picked !== null} title="Cancel this sale?" onclose={() => (picked = null)}>
	{#if picked}
		<form class="flex flex-col gap-4" onsubmit={cancel}>
			<p class="text-ink text-sm">
				{picked.sale.name} goes back to {username}.
				{#if picked.kind === 'auctions'}
					{picked.sale.price
						? `The highest bidder gets their ${liens(picked.sale.price)} back, and both are told.`
						: `${username} is told.`}
				{/if}
			</p>
			<Input label="Reason (optional)" placeholder="Price abuse" bind:value={reason} />
			{#if error}
				<p class="text-danger text-sm" role="alert">{error}</p>
			{/if}
			<div class="flex flex-wrap gap-3">
				<Button type="submit" variant="danger" disabled={sending}>
					{sending ? 'Cancelling…' : 'Cancel sale'}
				</Button>
				<Button variant="ghost" onclick={() => (picked = null)}>Keep it</Button>
			</div>
		</form>
	{/if}
</Modal>

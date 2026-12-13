<script lang="ts">
	import type { Card } from '#lib/card.js';
	import { getMyCards, getPlayerCards, createTrade } from '#lib/trades.js';
	import { onMount } from 'svelte';
	import { notifySuccess, notifyError } from '#lib/stores/notificationStore.js';
	import { Panel, Button } from '@rwby/design-core';
	import TradeGrid from '../../components/trade/TradeGrid.svelte';

	const urlParams = new URLSearchParams(window.location.search);
	const playerId = urlParams.get('playerId') ?? '';
	const playerName = urlParams.get('playerName') ?? 'Player';

	let myCards: Card[] = $state([]);
	let playerCards: Card[] = $state([]);
	let loadingMyCards = $state(true);
	let loadingPlayerCards = $state(true);
	let selectedMyCards: Card[] = $state([]);
	let selectedPlayerCards: Card[] = $state([]);
	let isSubmitting = $state(false);

	onMount(async () => {
		try {
			myCards = await getMyCards();
		} finally {
			loadingMyCards = false;
		}

		if (playerId) {
			try {
				playerCards = await getPlayerCards(playerId);
			} finally {
				loadingPlayerCards = false;
			}
		} else {
			loadingPlayerCards = false;
		}
	});

	function moveFromAtoB(source: Card[], target: Card[], cardId: string): Card[][] {
		const card = source.find((c) => c.id === cardId);
		if (card) {
			source = source.filter((c) => c.id !== cardId);
			target = [...target, card];
		}
		return [source, target];
	}

	function handleMyCardSelect(cardId: string) {
		[myCards, selectedMyCards] = moveFromAtoB(myCards, selectedMyCards, cardId);
	}

	function handlePlayerCardSelect(cardId: string) {
		[playerCards, selectedPlayerCards] = moveFromAtoB(playerCards, selectedPlayerCards, cardId);
	}

	async function proposeTrade() {
		if (!playerId || (selectedMyCards.length === 0 && selectedPlayerCards.length === 0)) {
			notifyError('Invalid trade: You must select at least one card to trade');
			return;
		}

		isSubmitting = true;
		try {
			let resp = await createTrade(playerId, selectedMyCards, selectedPlayerCards);
			if (resp.error) {
				return;
			}
			notifySuccess(`Trade offer sent to ${playerName}!`);

			// Reset the selected cards
			myCards = [...myCards, ...selectedMyCards];
			playerCards = [...playerCards, ...selectedPlayerCards];
			selectedMyCards = [];
			selectedPlayerCards = [];
		} catch (error) {
			notifyError('Failed to submit trade offer. Please try again.');
			console.error('Trade error:', error);
		} finally {
			isSubmitting = false;
		}
	}
</script>

<div class="px-4 py-2">
	<h1 class="font-display text-ink-hi mb-6 text-2xl font-bold tracking-tight">Trading Cards</h1>

	<div class="flex flex-col gap-6 md:flex-row">
		<!-- My Cards Section -->
		<div class="flex-1">
			<Panel variant="stone">
				<h2 class="font-display text-ink-hi mb-4 text-lg font-semibold">
					My Cards ({myCards.length})
				</h2>
				<TradeGrid
					cards={myCards}
					loading={loadingMyCards}
					maxHeight="70vh"
					cardSelect={handleMyCardSelect}
				/>
			</Panel>
		</div>

		<!-- Player Cards Section (Only show if playerid is provided) -->
		{#if playerId}
			<div class="flex-1">
				<Panel variant="stone">
					<h2 class="font-display text-ink-hi mb-4 text-lg font-semibold">
						Their Cards ({playerCards.length})
					</h2>
					<TradeGrid
						cards={playerCards}
						loading={loadingPlayerCards}
						maxHeight="70vh"
						cardSelect={handlePlayerCardSelect}
					/>
				</Panel>
			</div>
		{/if}
	</div>

	<!-- Trade Offer Section -->
	<div class="mt-8">
		<h2 class="font-display text-ink-hi mb-4 text-xl font-bold tracking-tight">Trade Offer</h2>
		<div class="flex flex-col gap-6 md:flex-row">
			<!-- My Offer Section -->
			<div class="flex-1">
				<Panel variant="void">
					<div class="flex items-center justify-between">
						<h3 class="font-display text-ink-hi mb-4 text-base font-semibold">
							My Offer ({selectedMyCards.length})
						</h3>
						{#if selectedMyCards.length > 0}
							<div class="mb-4">
								<Button
									variant="ghost"
									size="sm"
									onclick={() => {
										myCards = [...myCards, ...selectedMyCards];
										selectedMyCards = [];
									}}
								>
									Clear All
								</Button>
							</div>
						{/if}
					</div>
					<TradeGrid
						cards={selectedMyCards}
						loading={false}
						maxHeight="30vh"
						cardSelect={(cardId) => {
							[selectedMyCards, myCards] = moveFromAtoB(selectedMyCards, myCards, cardId);
						}}
					/>
				</Panel>
			</div>

			<!-- I Receive Section (Only show if playerid is provided) -->
			{#if playerId}
				<div class="flex-1">
					<Panel variant="void">
						<div class="flex items-center justify-between">
							<h3 class="font-display text-ink-hi mb-4 text-base font-semibold">
								I Receive ({selectedPlayerCards.length})
							</h3>
							{#if selectedPlayerCards.length > 0}
								<div class="mb-4">
									<Button
										variant="ghost"
										size="sm"
										onclick={() => {
											playerCards = [...playerCards, ...selectedPlayerCards];
											selectedPlayerCards = [];
										}}
									>
										Clear All
									</Button>
								</div>
							{/if}
						</div>
						<TradeGrid
							cards={selectedPlayerCards}
							loading={false}
							maxHeight="30vh"
							cardSelect={(cardId) => {
								[selectedPlayerCards, playerCards] = moveFromAtoB(
									selectedPlayerCards,
									playerCards,
									cardId
								);
							}}
						/>
					</Panel>
				</div>
			{/if}
		</div>

		<!-- Submit Trade Button -->
		{#if playerId && (selectedMyCards.length > 0 || selectedPlayerCards.length > 0)}
			<div class="mt-6 flex justify-center">
				<Button onclick={proposeTrade} disabled={isSubmitting}>
					{#if isSubmitting}
						<span class="flex items-center">
							<svg class="mr-2 h-4 w-4 animate-spin" viewBox="0 0 24 24">
								<circle
									class="opacity-25"
									cx="12"
									cy="12"
									r="10"
									stroke="currentColor"
									stroke-width="4"
								></circle>
								<path
									class="opacity-75"
									fill="currentColor"
									d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"
								></path>
							</svg>
							Processing...
						</span>
					{:else}
						Propose Trade to {playerName}
					{/if}
				</Button>
			</div>
		{/if}
	</div>
</div>

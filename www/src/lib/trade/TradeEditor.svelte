<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, Panel } from '@rwby/design-core';
	import { getCardIconUri } from '../card';
	import { myCards, theirCards } from './api';
	import CardPicker from './CardPicker.svelte';
	import { cardName, toggleCard, validateDraft } from './offer';
	import type { Draft, PickerCard } from './types';

	type Props = {
		/** Who the offer goes to; their cards fill the "You get" picker. */
		otherId: string;
		otherName?: string;
		title: string;
		submitLabel: string;
		initial?: Draft;
		/** The player's Liens when known; the server checks them again anyway. */
		myLiens?: number;
		/** Sends the draft; resolves with an error to show, or null when it went through. */
		onSubmit: (d: Draft) => Promise<string | null>;
		onCancel: () => void;
	};
	let {
		otherId,
		otherName = 'them',
		title,
		submitLabel,
		initial,
		myLiens = Infinity,
		onSubmit,
		onCancel
	}: Props = $props();

	// The draft starts from `initial` and is the editor's own after that.
	// svelte-ignore state_referenced_locally
	let draft = $state<Draft>({
		give: [...(initial?.give ?? [])],
		get: [...(initial?.get ?? [])],
		giveLiens: initial?.giveLiens ?? 0,
		getLiens: initial?.getLiens ?? 0
	});
	let mine = $state<PickerCard[]>([]);
	let theirs = $state<PickerCard[]>([]);
	let side = $state<'give' | 'get'>('give');
	let loadError = $state('');
	let error = $state('');
	let busy = $state(false);

	onMount(async () => {
		const [a, b] = await Promise.all([myCards(), theirCards(otherId)]);
		if (a.ok) mine = a.data;
		if (b.ok) theirs = b.data;
		loadError = !a.ok ? a.error : !b.ok ? b.error : '';
	});

	// Cards of an offer that are gone from the pool (sold meanwhile) still show by id.
	const pool = (s: 'give' | 'get') => (s === 'give' ? mine : theirs);
	const chosen = (s: 'give' | 'get') =>
		draft[s].map((id) => pool(s).find((c) => c.id === id)).filter((c): c is PickerCard => !!c);

	function liens(e: Event, s: 'giveLiens' | 'getLiens') {
		const raw = (e.currentTarget as HTMLInputElement).value;
		draft[s] = raw === '' ? 0 : Math.floor(Number(raw));
	}

	let problem = $derived(validateDraft(draft, myLiens));

	async function submit() {
		if (busy || problem) return;
		busy = true;
		error = (await onSubmit($state.snapshot(draft))) ?? '';
		busy = false;
	}
</script>

<div class="editor">
	<div class="body">
		<h2>{title}</h2>
		{#if loadError}<p class="err" role="alert">{loadError}</p>{/if}

		<div class="sides">
			{#each [['give', 'You give', 'giveLiens'], ['get', `You get from ${otherName}`, 'getLiens']] as const as [s, label, l] (s)}
				<Panel variant="void" class="side {side === s ? 'active' : ''}" aria-label={label}>
					<div class="sidehead">
						<h3>{label}</h3>
						<button type="button" class="add" onclick={() => (side = s)} aria-pressed={side === s}>
							{side === s ? 'Picking below' : '+ Add cards'}
						</button>
					</div>
					<ul class="chips">
						{#each chosen(s) as c (c.id)}
							<li>
								<img src={getCardIconUri(c.card_type)} alt="" />
								<span class="n">{cardName(c)}</span>
								<span class="lv">Lv {c.level}</span>
								<button
									type="button"
									aria-label={`Remove ${cardName(c)}`}
									onclick={() => (draft[s] = toggleCard(draft[s], c.id))}
								>
									×
								</button>
							</li>
						{:else}
							<li class="none">No cards</li>
						{/each}
					</ul>
					<label class="liens">
						<span>Liens</span>
						<input
							type="number"
							min="0"
							step="1"
							inputmode="numeric"
							value={draft[l]}
							oninput={(e) => liens(e, l)}
						/>
					</label>
				</Panel>
			{/each}
		</div>

		<CardPicker
			title={side === 'give' ? 'Pick from your cards' : `Pick from ${otherName}'s cards`}
			cards={pool(side)}
			selected={draft[side]}
			onToggle={(id) => (draft[side] = toggleCard(draft[side], id))}
		/>
	</div>

	<footer class="bar">
		<p class="msg" class:err={!!error} role="status">{error || problem || ''}</p>
		<Button variant="ghost" onclick={onCancel}>Cancel</Button>
		<Button disabled={busy || !!problem} onclick={submit}>{busy ? 'Sending…' : submitLabel}</Button>
	</footer>
</div>

<style>
	.editor {
		display: flex;
		flex-direction: column;
		min-height: 0;
		height: 100%;
	}
	.body {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		display: flex;
		flex-direction: column;
		gap: 14px;
		padding: 2px 2px 12px;
	}
	h2 {
		margin: 0;
		font-size: 20px;
		color: var(--ra-ink-hi);
	}
	.sides {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 12px;
	}
	:global(.ra-panel.side) {
		display: flex;
		flex-direction: column;
		gap: 8px;
		padding: 12px;
	}
	:global(.ra-panel.side.active) {
		border-color: var(--ra-torch);
	}
	.sidehead {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
	}
	h3 {
		margin: 0;
		font-size: 15px;
		color: var(--ra-ink-hi);
	}
	.add {
		font: inherit;
		font-size: 12px;
		padding: 3px 10px;
		color: var(--ra-torch-bright);
		background: none;
		border: 1px solid var(--ra-line);
		border-radius: 999px;
		cursor: pointer;
	}
	.chips {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 4px;
		max-height: 132px;
		overflow-y: auto;
	}
	.chips li {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 3px 6px;
		font-size: 13px;
		background: var(--ra-canvas-2);
		border-radius: var(--ra-radius-md);
	}
	.chips li.none {
		background: none;
		color: var(--ra-ink-faint);
	}
	.chips img {
		width: 28px;
		height: 28px;
		border-radius: 4px;
		object-fit: cover;
	}
	.chips .n {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		color: var(--ra-ink-hi);
	}
	.chips .lv {
		color: var(--ra-ink-lo);
		font-size: 12px;
	}
	.chips button {
		font: inherit;
		width: 24px;
		height: 24px;
		line-height: 1;
		color: var(--ra-ink);
		background: none;
		border: 0;
		cursor: pointer;
	}
	.liens {
		display: flex;
		align-items: center;
		gap: 8px;
		font-size: 13px;
		color: var(--ra-ink-lo);
	}
	.liens input {
		flex: 1;
		min-width: 0;
		min-height: 34px;
		padding: 2px 8px;
		font: inherit;
		text-align: right;
		color: var(--ra-torch-bright);
		background: var(--ra-canvas-0);
		border: 1px solid var(--ra-line);
		border-radius: var(--ra-radius-md);
	}
	.bar {
		display: flex;
		align-items: center;
		justify-content: flex-end;
		gap: 10px;
		padding: 10px 2px 0;
		border-top: 1px solid var(--ra-line);
		background: var(--ra-canvas-1);
	}
	.msg {
		flex: 1;
		margin: 0;
		font-size: 13px;
		color: var(--ra-ink-lo);
	}
	.err {
		color: #ff8a8a;
	}
	@media (max-width: 640px) {
		.sides {
			grid-template-columns: 1fr;
		}
		.chips {
			max-height: 96px;
		}
	}
</style>

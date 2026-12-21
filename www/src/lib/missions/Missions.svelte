<script lang="ts">
	// Missions and hunts: what is out and when it comes back, and sending a
	// card away, picked from the collection. Rewards still arrive by DM when
	// the card returns, as with /mission and /hunt.
	import { onMount } from 'svelte';
	import { Button, tierToken } from '@rwby/design-core';
	import {
		getMissions,
		startMission,
		type ExpeditionKind,
		type Missions,
		type OwnedCard
	} from '../activity/api';
	import Collection from '../collection/Collection.svelte';
	import Screen from '../activity/Screen.svelte';
	import { pickRefusal, relTime } from './rules';
	import { getCardIconUri } from '../card';

	type Props = { onLeave: () => void };
	let { onLeave }: Props = $props();

	let missions = $state<Missions | null>(null);
	let error = $state<string | null>(null);
	let notice = $state<{ text: string; ok: boolean } | null>(null);
	// The kind a card is being picked for; null shows the list.
	let picking = $state<ExpeditionKind | null>(null);

	let now = $state(Date.now());
	$effect(() => {
		const t = setInterval(() => (now = Date.now()), 15_000);
		return () => clearInterval(t);
	});

	onMount(load);

	async function load(): Promise<void> {
		const res = await getMissions();
		if (res.ok) missions = res.data;
		else error = res.error;
	}

	async function send(kind: ExpeditionKind, card: OwnedCard): Promise<void> {
		picking = null;
		const res = await startMission(kind.kind, card.id);
		if (!res.ok) {
			notice = { text: res.error, ok: false };
			return;
		}
		missions = res.data.missions;
		notice = { text: res.data.message, ok: true };
	}

	const hours = (s: number) => `${Math.round(s / 3600)} h`;
</script>

{#if picking}
	{@const kind = picking}
	<Collection
		onLeave={() => (picking = null)}
		pick={{
			title: `Send on a ${kind.kind}`,
			action: 'Send',
			refuse: (c, selectedId) => pickRefusal(kind.kind, c, selectedId),
			onPick: (c) => send(kind, c)
		}}
	/>
{:else}
	<Screen title="Missions" onBack={onLeave}>
		{#if error}
			<p class="act-empty">{error}</p>
		{:else if !missions}
			<p class="act-empty">Loading…</p>
		{:else}
			{#if notice}<p class="act-notice" class:bad={!notice.ok}>{notice.text}</p>{/if}
			<ul class="act-list">
				{#each missions.kinds as kind (kind.kind)}
					{@const out = missions.expeditions.find((e) => e.kind === kind.kind)}
					<li class="act-row" class:gold={!!out}>
						{#if out}
							<img
								class="act-icon ra-cutout"
								style="--ra-art-tier: var({tierToken(out.card.rarity, out.card.grimm)})"
								src={getCardIconUri(out.card.cardType)}
								alt=""
							/>
							<span class="act-text">
								<span class="act-title">
									{kind.label}: {out.card.name} <span class="act-lvl">Lv {out.card.level}</span>
								</span>
								<span class="act-sub">{out.title}, back in {relTime(out.endsAt, now)}</span>
							</span>
						{:else}
							<span class="act-icon empty" aria-hidden="true"></span>
							<span class="act-text">
								<span class="act-title">{kind.label}</span>
								<span class="act-sub">
									Sends {kind.takes === 'grimm' ? 'a Grimm' : 'a character'} for {hours(
										kind.seconds
									)}
								</span>
							</span>
							<Button class="act-action" onclick={() => (picking = kind)}>Send</Button>
						{/if}
					</li>
				{/each}
			</ul>
			<p class="act-note">Rewards arrive by DM when the card comes back.</p>
		{/if}
	</Screen>
{/if}

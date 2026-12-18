<script lang="ts">
	import { fmtWhen, fmtWhenFull, formatEvent, type EventItem } from '#lib/admin/events.js';
	import PlayerLink from '#lib/admin/PlayerLink.svelte';

	interface Props {
		events: EventItem[];
		/** The line an empty table shows. */
		empty?: string;
	}

	let { events, empty = 'No events recorded yet.' }: Props = $props();

	// A uuid is long; its first block is enough to tell cards apart, and the
	// full one sits in the href and the hover title.
	const short = (id: string) => id.split('-')[0] ?? id;
</script>

{#if events.length === 0}
	<p class="text-ink-faint py-10 text-center text-xs">{empty}</p>
{:else}
	<div class="overflow-x-auto">
		<table class="w-full text-left text-sm">
			<thead>
				<tr class="text-ink-faint font-display text-[11px] font-semibold tracking-wider uppercase">
					<th class="px-2 py-2 font-semibold">When</th>
					<th class="px-2 py-2 font-semibold">What</th>
					<th class="px-2 py-2 font-semibold">Player</th>
					<th class="px-2 py-2 font-semibold">Other</th>
					<th class="px-2 py-2 font-semibold">Card</th>
					<th class="px-2 py-2 font-semibold">Ref</th>
				</tr>
			</thead>
			<tbody>
				{#each events as e (e.id)}
					<tr class="border-line border-t">
						<td class="text-ink-lo px-2 py-2 whitespace-nowrap" title={fmtWhenFull(e.at)}>
							{fmtWhen(e.at)}
						</td>
						<td class="text-ink px-2 py-2">{formatEvent(e)}</td>
						<td class="px-2 py-2"><PlayerLink id={e.playerId} /></td>
						<td class="px-2 py-2">
							{#if e.otherPlayerId}
								<PlayerLink id={e.otherPlayerId} />
							{:else}
								<span class="text-ink-faint">—</span>
							{/if}
						</td>
						<td class="px-2 py-2">
							{#if e.cardId}
								<a
									href="/admin/monitoring/events/?card={e.cardId}"
									title={e.cardId}
									class="text-torch-bright hover:underline"
								>
									{short(e.cardId)}
								</a>
							{:else}
								<span class="text-ink-faint">—</span>
							{/if}
						</td>
						<td class="px-2 py-2">
							{#if e.refId}
								<a
									href="/admin/monitoring/events/?ref={e.refId}"
									title={e.refId}
									class="text-torch-bright hover:underline"
								>
									{short(e.refId)}
								</a>
							{:else}
								<span class="text-ink-faint">—</span>
							{/if}
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{/if}

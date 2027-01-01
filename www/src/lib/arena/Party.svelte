<script lang="ts">
	import { getCardIconUri } from '../card';
	import Bar from './Bar.svelte';
	import type { PartyEntry } from './fight.svelte';

	// Everyone in the fight, with their damage and health.

	let { party }: { party: PartyEntry[] } = $props();
</script>

<div class="party">
	{#each party as m (m.id)}
		<div class={['m', { self: m.me, down: m.down }]}>
			<img class="ra-cutout" src={getCardIconUri(m.card)} alt="" />
			<div><span class="dl">{m.dl}</span>{m.name}</div>
			<Bar value={m.hp} max={m.mhp} />
		</div>
	{/each}
</div>

<style>
	.party {
		position: absolute;
		top: 10px;
		left: 10px;
		display: flex;
		flex-direction: column;
		gap: 6px;
		width: 180px;
		--bar-height: 6px;
		--bar-border: 1px;
	}
	.party .m {
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 1px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		padding: 4px 6px;
		display: grid;
		grid-template-columns: 26px 1fr;
		gap: 2px 6px;
		align-items: center;
		font-size: 12px;
	}
	.party .m img {
		width: 26px;
		height: 26px;
		border-radius: 50%;
		grid-row: span 2;
		object-fit: cover;
	}
	.party .m.down {
		opacity: 0.5;
	}
	.party .m.self {
		border-color: var(--ra-torch);
	}
	.party .m .dl {
		color: var(--ra-ink-lo);
		font-size: 10px;
		float: right;
	}
	/* --hud-top comes from the HUD: Discord's own bar lies over the top. */
	@media (max-height: 520px), (pointer: coarse) {
		.party {
			width: 118px;
			gap: 3px;
			top: calc(var(--hud-top) + 42px);
			left: max(6px, env(safe-area-inset-left));
		}
		.party .m {
			font-size: 10px;
			grid-template-columns: 18px 1fr;
			padding: 2px 4px;
		}
		.party .m img {
			width: 18px;
			height: 18px;
		}
	}
</style>

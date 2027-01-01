<script lang="ts">
	import { Panel, ProgressBar } from '@rwby/design-core';
	import { getHunt, nextGoal, timeLeft, type Hunt } from './hunt.js';

	// The community hunt, on the homepage and the Activity's Home: the vote
	// while it is open, then the shared count. Renders nothing without one.

	let { class: className = '' }: { class?: string } = $props();

	let hunt = $state<Hunt | null>(null);
	let now = $state(Date.now());

	$effect(() => {
		async function load() {
			now = Date.now();
			const res = await getHunt();
			// A failed read keeps what is shown.
			if (res.meta?.success === true) hunt = res.data;
		}
		load();
		const t = setInterval(load, 60_000);
		return () => clearInterval(t);
	});

	const goal = $derived(hunt ? nextGoal(hunt) : undefined);
	const byShare = $derived(hunt ? [...hunt.teams].sort((a, b) => b.share - a.share) : []);
</script>

{#if hunt}
	<div class={className}>
		<Panel variant="stone" aria-label={hunt.name}>
			<div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 text-left">
				<h2 class="font-display text-ink-hi text-lg font-semibold">{hunt.name}</h2>
				<p class="text-ink-lo text-sm">
					{#if hunt.status === 'finished'}
						Over
					{:else}
						{hunt.status === 'voting' ? 'Vote' : 'Hunt'} ends in {timeLeft(hunt.endsAt, now)}
					{/if}
				</p>
			</div>

			{#if hunt.status === 'voting'}
				<p class="text-ink mt-2 text-left text-sm">
					Vote with <code class="text-ink-hi">/event</code> in Discord. The top {hunt.picks} teams go
					to the hunt.
				</p>
				<ul class="mt-4 grid gap-x-6 gap-y-3 sm:grid-cols-2">
					{#each byShare as team (team.name)}
						<li class="text-left">
							<div class="mb-1 flex justify-between gap-3 text-sm">
								<span class="text-ink-hi">{team.name}</span>
								<span class="text-ink-lo">{team.share}%</span>
							</div>
							<ProgressBar
								value={team.share}
								max={100}
								variant="lien"
								ariaLabel="{team.name}, percent of voters"
							/>
						</li>
					{/each}
				</ul>
			{:else}
				{#if goal && hunt.status === 'hunting'}
					<p class="text-ink mt-2 text-left text-sm">
						Win arenas in any server to release the teams. <strong class="text-ink-hi">
							{goal.name}
						</strong>
						comes at {goal.goal} wins.
					</p>
					<div class="mt-4 flex items-center gap-3">
						<ProgressBar
							value={hunt.wins}
							max={goal.goal}
							variant="lien"
							ariaLabel="Arenas won for {goal.name}"
						/>
						<span class="text-ink-hi shrink-0 text-sm">{hunt.wins}/{goal.goal}</span>
					</div>
				{:else}
					<p class="text-ink mt-2 text-left text-sm">{hunt.wins} arenas won together.</p>
				{/if}
				<ul class="mt-4 flex flex-wrap gap-2">
					{#each hunt.teams as team (team.name)}
						<li
							class="rounded-[var(--ra-radius-md)] border px-3 py-1 text-sm {team.released
								? 'border-torch-dim text-ink-hi'
								: 'border-line text-ink-lo'}"
						>
							{team.name}: {team.released ? 'released' : `${team.goal} wins`}
						</li>
					{/each}
				</ul>
			{/if}
		</Panel>
	</div>
{/if}

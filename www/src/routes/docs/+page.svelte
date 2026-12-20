<script lang="ts">
	import { Panel } from '@rwby/design-core';
	import { DOC_GROUPS, DOC_PAGES, docHref } from '#lib/docs/manifest.js';
</script>

<svelte:head>
	<title>Docs · RWBY Adventures</title>
	<meta
		name="description"
		content="How to play RWBY Adventures: cards, dungeons, duels, trading and every command."
	/>
</svelte:head>

<header class="max-w-2xl">
	<h1 class="font-display text-ink-hi text-4xl font-bold tracking-tight">The guide</h1>
	<p class="text-ink mt-3">
		How the game works, one page at a time. New here? Start with getting started. Everything else is
		a click away in the margin.
	</p>
</header>

{#each DOC_GROUPS as group (group)}
	<section class="mt-10">
		<h2 class="text-ink-faint text-xs font-semibold tracking-widest uppercase">{group}</h2>
		<div class="mt-4 grid gap-4 sm:grid-cols-2">
			{#each DOC_PAGES.filter((p) => p.group === group) as p (p.slug)}
				<a
					href={docHref(p.slug)}
					class="block transition duration-150 ease-[var(--ra-ease-out)] hover:-translate-y-0.5 hover:brightness-110"
				>
					<Panel variant="stone">
						<h3 class="font-display text-ink-hi font-semibold">{p.title}</h3>
						<p class="text-ink mt-2 text-sm leading-relaxed">{p.blurb}</p>
					</Panel>
				</a>
			{/each}
		</div>
	</section>
{/each}

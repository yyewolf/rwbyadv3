<script lang="ts">
	import { Panel } from '@rwby/design-core';
	import { DEV_DOC_GROUPS, DEV_DOC_PAGES, devDocHref } from '#lib/docs/manifest.js';

	const description =
		'How RWBY Adventures is built: the Go bot, the fight engine, the web app, and how changes ship.';
</script>

<svelte:head>
	<title>Developer docs · RWBY Adventures</title>
	<meta name="description" content={description} />
	<link rel="canonical" href="https://rwbyadventures.com/docs/developer/" />
	<meta property="og:title" content="Developer docs · RWBY Adventures" />
	<meta property="og:description" content={description} />
	<meta property="og:url" content="https://rwbyadventures.com/docs/developer/" />
</svelte:head>

<header class="max-w-2xl">
	<h1 class="font-display text-ink-hi text-4xl font-bold tracking-tight">Developer docs</h1>
	<p class="text-ink mt-3">
		How the game is built and how to change it. New here: read Architecture, then Local setup.
	</p>
</header>

{#each DEV_DOC_GROUPS as group (group)}
	<section class="mt-10">
		<h2 class="text-ink-faint text-xs font-semibold tracking-widest uppercase">{group}</h2>
		<div class="mt-4 grid gap-4 sm:grid-cols-2">
			{#each DEV_DOC_PAGES.filter((p) => p.group === group) as p (p.slug)}
				<a
					href={devDocHref(p.slug)}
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

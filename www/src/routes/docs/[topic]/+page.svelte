<script lang="ts">
	import { docComponent } from '#lib/docs/content.js';
	import { DOC_PAGES, docHref } from '#lib/docs/manifest.js';
	import CommandsTables from '#lib/docs/CommandsTables.svelte';

	let { data } = $props();

	const Content = $derived(docComponent(data.slug));

	// The manifest blurb is the page's one-line summary, so it doubles as the
	// description in link previews.
	const blurb = $derived(DOC_PAGES.find((page) => page.slug === data.slug)?.blurb ?? '');

	const neighborLink =
		'border-line bg-surface text-ink rounded-[var(--ra-radius-md)] border px-4 py-2.5 text-sm font-semibold transition duration-150 ease-[var(--ra-ease-out)] hover:brightness-110';
</script>

<svelte:head>
	<title>{data.title} · RWBY Adventures</title>
	<link rel="canonical" href="https://rwbyadventures.com/docs/{data.slug}/" />
	<meta property="og:title" content="{data.title} · RWBY Adventures" />
	<meta property="og:description" content={blurb} />
	<meta property="og:url" content="https://rwbyadventures.com/docs/{data.slug}/" />
</svelte:head>

{#if Content}
	<article class="ra-prose prose max-w-none">
		<Content />
		{#if data.slug === 'commands'}
			<!-- The tables are generated data, not prose: they render under the
			     intro from commands.generated.ts, which docsgen keeps in sync. -->
			<CommandsTables />
		{/if}
	</article>
{:else}
	<p class="text-ink-lo">
		The source for this page is missing. The manifest lists it, the markdown does not exist.
	</p>
{/if}

<nav class="border-line mt-12 grid gap-3 border-t pt-6 sm:grid-cols-2">
	{#if data.neighbors.prev}
		<a href={docHref(data.neighbors.prev.slug)} class="{neighborLink} justify-self-start">
			← {data.neighbors.prev.title}
		</a>
	{:else}
		<span></span>
	{/if}
	{#if data.neighbors.next}
		<a
			href={docHref(data.neighbors.next.slug)}
			class="{neighborLink} justify-self-end sm:text-right"
		>
			{data.neighbors.next.title} →
		</a>
	{/if}
</nav>

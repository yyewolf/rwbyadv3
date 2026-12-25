<script lang="ts">
	import { devDocComponent } from '#lib/docs/content.js';
	import { devDocHref } from '#lib/docs/manifest.js';

	let { data } = $props();

	const Content = $derived(devDocComponent(data.slug));

	const neighborLink =
		'border-line bg-surface text-ink rounded-[var(--ra-radius-md)] border px-4 py-2.5 text-sm font-semibold transition duration-150 ease-[var(--ra-ease-out)] hover:brightness-110';
</script>

<svelte:head>
	<title>{data.title} · RWBY Adventures developers</title>
	<link rel="canonical" href="https://rwbyadventures.com/docs/developer/{data.slug}/" />
	<meta property="og:title" content="{data.title} · RWBY Adventures developers" />
	<meta property="og:description" content={data.blurb} />
	<meta property="og:url" content="https://rwbyadventures.com/docs/developer/{data.slug}/" />
</svelte:head>

{#if Content}
	<article class="ra-prose prose max-w-none">
		<Content />
	</article>
{:else}
	<p class="text-ink-lo">
		The source for this page is missing. The manifest lists it, the markdown does not exist.
	</p>
{/if}

<nav class="border-line mt-12 grid gap-3 border-t pt-6 sm:grid-cols-2">
	{#if data.neighbors.prev}
		<a href={devDocHref(data.neighbors.prev.slug)} class="{neighborLink} justify-self-start">
			← {data.neighbors.prev.title}
		</a>
	{:else}
		<span></span>
	{/if}
	{#if data.neighbors.next}
		<a
			href={devDocHref(data.neighbors.next.slug)}
			class="{neighborLink} justify-self-end sm:text-right"
		>
			{data.neighbors.next.title} →
		</a>
	{/if}
</nav>

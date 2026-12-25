<script lang="ts">
	import { RELEASES } from '#lib/content/changelog.generated.js';
	import SiteHeader from '#lib/site/SiteHeader.svelte';
	import SiteFooter from '#lib/site/SiteFooter.svelte';
</script>

<svelte:head>
	<title>Changelog · RWBY Adventures</title>
	<meta name="description" content="What each RWBY Adventures release changed, in plain words." />
	<link rel="canonical" href="https://rwbyadventures.com/changelog/" />
	<meta property="og:title" content="Changelog · RWBY Adventures" />
	<meta
		property="og:description"
		content="What each RWBY Adventures release changed, in plain words."
	/>
	<meta property="og:url" content="https://rwbyadventures.com/changelog/" />
</svelte:head>

<div class="ra-backdrop font-body min-h-screen">
	<SiteHeader />
	<main id="main" class="mx-auto max-w-2xl px-4 py-12 sm:px-6 sm:py-16">
		<h1 class="font-display text-ink-hi text-4xl font-bold tracking-tight">Changelog</h1>
		<p class="text-ink mt-3">What each release changed, in plain words.</p>

		{#if RELEASES.length === 0}
			<p class="text-ink-lo mt-10">No notes yet. Notes land here with each release.</p>
		{/if}

		{#each [...RELEASES].reverse() as release (release.version)}
			<section class="mt-12">
				<h2 class="font-display text-ink-hi text-2xl font-bold tracking-tight">
					{release.version}
					{#if !release.date}
						<span
							class="text-ink-faint ml-2 align-middle text-xs font-semibold tracking-widest uppercase"
						>
							unreleased
						</span>
					{/if}
				</h2>
				{#if release.date}
					<p class="text-ink-faint mt-1 text-sm">
						<time datetime={release.date}>{release.date}</time>
					</p>
				{/if}
				<ul class="marker:text-ink-faint mt-4 list-disc space-y-2 pl-5">
					{#each release.notes as note (note)}
						<li class="text-ink">{note}</li>
					{/each}
				</ul>
			</section>
		{/each}
	</main>
	<SiteFooter />
</div>

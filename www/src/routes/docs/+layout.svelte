<script lang="ts">
	import { page } from '$app/state';
	import { DOC_GROUPS, DOC_PAGES, docHref } from '#lib/docs/manifest.js';

	let { children } = $props();

	// Same active-link rule as the design system docs: aria-current does the
	// visual work, so screen readers get it for free.
	const linkClass = (href: string) =>
		`block rounded-[var(--ra-radius-sm)] px-2 py-1 text-sm transition-colors duration-150 ${
			page.url.pathname === href
				? 'bg-canvas-3 font-semibold text-ink-hi'
				: 'text-ink-lo hover:bg-canvas-3 hover:text-ink-hi'
		}`;
</script>

<div class="ra-backdrop font-body min-h-screen">
	<div class="mx-auto flex max-w-6xl flex-col gap-8 px-4 py-8 sm:px-6 lg:flex-row lg:gap-10">
		<aside class="lg:w-56 lg:shrink-0">
			<nav aria-label="Docs" class="lg:sticky lg:top-6">
				<a
					href="/docs/"
					class="font-display text-ink-hi flex items-baseline gap-2 text-base font-bold tracking-tight"
				>
					<span class="text-torch">RWBY Adventures</span>
					<span class="text-ink-faint text-xs font-semibold tracking-widest uppercase">Guide</span>
				</a>
				{#each DOC_GROUPS as group (group)}
					<div class="mt-5 first:mt-4">
						<h2
							class="text-ink-faint hidden text-xs font-semibold tracking-widest uppercase lg:block"
						>
							{group}
						</h2>
						<ul class="mt-1 flex flex-wrap gap-1 lg:block">
							{#each DOC_PAGES.filter((p) => p.group === group) as p (p.slug)}
								<li>
									<a
										href={docHref(p.slug)}
										aria-current={page.url.pathname === docHref(p.slug) ? 'page' : undefined}
										class={linkClass(docHref(p.slug))}
									>
										{p.title}
									</a>
								</li>
							{/each}
						</ul>
					</div>
				{/each}
			</nav>
		</aside>
		<div class="min-w-0 flex-1">
			{@render children()}
		</div>
	</div>
</div>

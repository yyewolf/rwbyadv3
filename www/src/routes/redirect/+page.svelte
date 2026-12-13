<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Panel } from '@rwby/design-core';

	// Define allowed redirect destinations
	// fullLoad leaves the SvelteKit app: the dungeon game is a page of its own.
	const allowedRedirects: Record<string, { route: string; params: string[]; fullLoad?: boolean }> =
		{
			market: { route: '/market', params: [] },
			home: { route: '/', params: [] },
			trades: { route: '/trade', params: ['playerId'] },
			dungeons: { route: '/dungeons/', params: ['dungeonId'], fullLoad: true }
		};

	// Loading state
	let loading = true;
	let error: string | null = null;
	let destination: string = '';
	let countdown: number = 3;
	let timer: ReturnType<typeof setInterval>;

	onMount(() => {
		try {
			// Get the 'to' parameter from the URL
			const to = page.url.searchParams.get('to');

			// Check if parameter exists and is in our allowed list
			if (to && allowedRedirects[to]) {
				// Set destination name for display
				destination = to.charAt(0).toUpperCase() + to.slice(1);

				// Start countdown
				timer = setInterval(() => {
					countdown--;
					if (countdown <= 0) {
						clearInterval(timer);
						// Redirect to route passing the GET parameters along
						const params = new URLSearchParams();
						allowedRedirects[to].params.forEach((param) => {
							if (page.url.searchParams.has(param)) {
								params.set(param, page.url.searchParams.get(param) || '');
							}
						});
						const target = allowedRedirects[to].route + '?' + params.toString();
						if (allowedRedirects[to].fullLoad) {
							window.location.assign(target);
						} else {
							goto(target);
						}
					}
				}, 1000);
			} else {
				// Handle invalid or missing redirect parameter
				error = 'Invalid redirect destination';
				// Default fallback - redirect to home after a delay
				timer = setInterval(() => {
					countdown--;
					if (countdown <= 0) {
						clearInterval(timer);
						goto('/');
					}
				}, 1000);
			}
		} catch (e) {
			error = 'An error occurred during redirection';
			console.error(e);

			// Default fallback with countdown
			timer = setInterval(() => {
				countdown--;
				if (countdown <= 0) {
					clearInterval(timer);
					goto('/');
				}
			}, 1000);
		} finally {
			loading = false;
		}

		return () => {
			if (timer) clearInterval(timer);
		};
	});
</script>

<div class="ra-backdrop font-body flex h-screen w-full items-center justify-center px-4">
	<div class="panel-card w-full max-w-md">
		<Panel variant="stone">
			<div class="text-center">
				{#if loading}
					<div class="font-display text-ink-hi mb-4 text-2xl font-semibold">
						Preparing your redirect...
					</div>
					<div
						class="border-torch mx-auto h-16 w-16 animate-spin rounded-full border-4 border-r-transparent"
					></div>
				{:else if error}
					<div class="mb-6">
						<div class="text-danger mb-2 text-4xl">⚠️</div>
						<div class="text-danger font-display mb-4 text-2xl font-semibold">{error}</div>
						<p class="text-ink mb-4">
							Redirecting to home page in
							<span class="text-torch font-bold">{countdown}</span> seconds...
						</p>
						<div class="bg-canvas-3 h-2.5 w-full rounded-full">
							<div
								class="bg-torch h-2.5 rounded-full transition-all duration-1000"
								style="width: {(countdown / 3) * 100}%"
							></div>
						</div>
					</div>
				{:else}
					<div class="mb-6">
						<div class="text-torch mb-2 text-4xl">✓</div>
						<div class="font-display text-ink-hi mb-4 text-2xl font-semibold">
							Redirecting you to {destination}
						</div>
						<p class="text-ink mb-4">
							You will be redirected in
							<span class="text-torch font-bold">{countdown}</span> seconds...
						</p>
						<div class="bg-canvas-3 h-2.5 w-full rounded-full">
							<div
								class="bg-torch h-2.5 rounded-full transition-all duration-1000"
								style="width: {(countdown / 3) * 100}%"
							></div>
						</div>
					</div>
					<div
						class="border-torch mx-auto h-16 w-16 animate-spin rounded-full border-4 border-r-transparent"
					></div>
				{/if}
			</div>
		</Panel>
	</div>
</div>

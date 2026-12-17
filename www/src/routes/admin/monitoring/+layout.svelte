<script lang="ts">
	import { onMount } from 'svelte';
	import { Toaster } from '@rwby/design-core';
	import { getAdminMe } from '#lib/admin/api.js';
	import Nav from '#lib/admin/Nav.svelte';

	let { children } = $props();

	// Who is asking: 'loading' until /me answers, then in or out. A visitor
	// without a session never lands here — their answer carries a redirect
	// to Discord login, which the request helper follows by itself.
	let state = $state<'loading' | 'ok' | 'forbidden'>('loading');

	onMount(async () => {
		const res = await getAdminMe();
		state = res.meta?.success === true && res.data?.isAdmin === true ? 'ok' : 'forbidden';
	});
</script>

<Toaster />

{#if state === 'ok'}
	<div class="ra-backdrop font-body flex min-h-screen flex-col md:flex-row">
		<Nav />
		<main class="min-w-0 flex-1 overflow-x-hidden px-4 py-5 md:px-8 md:py-7">
			{@render children()}
		</main>
	</div>
{:else if state === 'forbidden'}
	<div class="ra-backdrop font-body flex min-h-screen items-center justify-center p-6">
		<p class="text-ink text-sm">You're not allowed here.</p>
	</div>
{:else}
	<div class="ra-backdrop font-body min-h-screen"></div>
{/if}

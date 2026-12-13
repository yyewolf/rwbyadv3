<script lang="ts">
	import { onMount } from 'svelte';
	import { gsap } from 'gsap';

	export let title: string;

	onMount(() => {
		gsap.from('.market-header', {
			opacity: 0,
			y: -20,
			duration: 0.7,
			ease: 'power2.out'
		});
	});
</script>

<div class="mx-auto px-4 lg:px-16">
	<div class="market-header flex w-full flex-row items-center justify-between p-4">
		<h1 class="font-display text-ink-hi text-2xl font-bold tracking-tight">{title}</h1>
	</div>

	<slot />
</div>

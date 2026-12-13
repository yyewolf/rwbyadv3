<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';

  interface Props extends HTMLAttributes<HTMLElement> {
    variant?: 'card' | 'text' | 'block';
  }

  let { variant = 'card', class: className, ...rest }: Props = $props();

  const BLOCK_STYLE = 'background-color: var(--ra-canvas-3);';

  let rootClass = $derived(
    [`ra-skeleton ra-skeleton-${variant} flex flex-col gap-2`, className]
      .filter(Boolean)
      .join(' '),
  );
</script>

<!-- aria-hidden stays explicit: skeletons are decorative no matter what the
     consumer passes in through rest. -->
<div {...rest} class={rootClass} aria-hidden="true">
  {#if variant === 'card'}
    <div
      class="ra-skeleton-piece h-40 w-full animate-pulse rounded-[var(--ra-radius-lg)]"
      style={BLOCK_STYLE}
    ></div>
  {:else if variant === 'text'}
    <div
      class="ra-skeleton-piece h-3 w-full animate-pulse rounded-full"
      style={BLOCK_STYLE}
    ></div>
    <div
      class="ra-skeleton-piece h-3 w-full animate-pulse rounded-full"
      style={BLOCK_STYLE}
    ></div>
    <div
      class="ra-skeleton-piece h-3 w-2/3 animate-pulse rounded-full"
      style={BLOCK_STYLE}
    ></div>
  {:else}
    <div
      class="ra-skeleton-piece h-24 w-full animate-pulse rounded-[var(--ra-radius-md)]"
      style={BLOCK_STYLE}
    ></div>
  {/if}
</div>

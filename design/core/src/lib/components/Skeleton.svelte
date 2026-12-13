<script lang="ts">
  interface Props {
    variant?: 'card' | 'text' | 'block';
  }

  let { variant = 'card' }: Props = $props();

  const BLOCK_STYLE = 'background-color: var(--ra-canvas-3);';
</script>

<div class="ra-skeleton ra-skeleton-{variant} flex flex-col gap-2" aria-hidden="true">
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

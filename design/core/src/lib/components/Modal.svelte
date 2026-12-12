<script lang="ts">
  import type { Snippet } from 'svelte';

  import Panel from './Panel.svelte';

  interface Props {
    open: boolean;
    title: string;
    rarity?: number;
    onclose?: () => void;
    children: Snippet;
  }

  let { open, title, rarity, onclose, children }: Props = $props();

  function handleKeydown(event: KeyboardEvent): void {
    if (open && event.key === 'Escape') onclose?.();
  }

  function handleBackdropClick(event: MouseEvent): void {
    if (event.target === event.currentTarget) onclose?.();
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
  <!-- Backdrop is --ra-canvas-0 (#120A1C) at 70% opacity: rgb(18 10 28 / 0.7).
       Escape is handled globally in svelte:window; the backdrop click is pointer-only. -->
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <div
    class="ra-modal-backdrop fixed inset-0 z-40 flex items-center justify-center p-4"
    style="background-color: rgb(18 10 28 / 0.7);"
    role="presentation"
    onclick={handleBackdropClick}
  >
    <div
      class="ra-modal w-full max-w-lg"
      role="dialog"
      aria-modal="true"
      aria-label={title}
    >
      <Panel variant="void" {rarity}>
        {#snippet header()}
          <h2>{title}</h2>
        {/snippet}
        {@render children()}
      </Panel>
    </div>
  </div>
{/if}

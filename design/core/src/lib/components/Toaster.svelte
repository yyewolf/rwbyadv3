<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';

  import { toasts, type ToastFlavor } from '../stores/toasts.js';

  interface Props extends HTMLAttributes<HTMLElement> {}

  let { class: className, ...rest }: Props = $props();

  const FLAVOR_EDGE: Record<ToastFlavor, string> = {
    info: 'var(--ra-rarity-rare-bright)',
    success: 'var(--ra-rarity-uncommon-bright)',
    danger: 'var(--ra-rarity-collector-bright)',
  };

  function toastStyle(flavor?: ToastFlavor): string {
    return `border-color: ${flavor ? FLAVOR_EDGE[flavor] : 'var(--ra-line)'};`;
  }

  let rootClass = $derived(
    [
      'ra-toaster pointer-events-none fixed bottom-4 right-4 z-50 flex w-80 flex-col gap-2',
      className,
    ]
      .filter(Boolean)
      .join(' '),
  );
</script>

<aside {...rest} class={rootClass}>
  {#each $toasts as toast (toast.id)}
    <div
      class="ra-toast pointer-events-auto rounded-[var(--ra-radius-md)] border bg-surface-raised p-3 shadow-lg"
      style={toastStyle(toast.flavor)}
      role="status"
    >
      <p
        class="ra-toast-title font-display text-sm font-semibold tracking-wide text-ink-hi"
      >
        {toast.title}
      </p>
      {#if toast.body}
        <p class="ra-toast-body mt-1 text-xs text-ink-lo">{toast.body}</p>
      {/if}
    </div>
  {/each}
</aside>

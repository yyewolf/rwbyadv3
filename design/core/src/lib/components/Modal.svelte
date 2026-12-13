<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';

  import Panel from './Panel.svelte';

  interface Props extends HTMLAttributes<HTMLDivElement> {
    open: boolean;
    title: string;
    rarity?: number;
    onclose?: () => void;
    children: Snippet;
  }

  let { open, title, rarity, onclose, children, class: className, ...rest }: Props = $props();

  let dialog = $state<HTMLDivElement>();
  let previousFocus: Element | null = null;

  // Focus management: focus the dialog when it opens, keep Tab and Shift+Tab
  // cycling inside it while it is open, and hand focus back to the
  // previously-focused element when it closes. Effects never run during
  // SSR/prerender, and this one only touches the document while `open` is true.
  $effect(() => {
    if (!open) return;
    previousFocus = document.activeElement;
    dialog?.focus();
    return () => {
      if (previousFocus instanceof HTMLElement) previousFocus.focus();
      previousFocus = null;
    };
  });

  // Standard tabbable heuristic for what a modal is likely to contain. The
  // dialog container itself ([tabindex="-1"]) is not a cycle member; Tab from
  // it enters the cycle at the front, Shift+Tab at the back.
  const TABBABLE_SELECTOR = [
    'a[href]',
    'button:not([disabled])',
    'input:not([disabled])',
    'select:not([disabled])',
    'textarea:not([disabled])',
    '[tabindex]:not([tabindex="-1"])',
  ].join(', ');

  function tabbables(): HTMLElement[] {
    if (!dialog) return [];
    return [...dialog.querySelectorAll<HTMLElement>(TABBABLE_SELECTOR)];
  }

  function trapTab(event: KeyboardEvent): void {
    const items = tabbables();
    if (items.length === 0) {
      event.preventDefault();
      dialog?.focus();
      return;
    }

    const active = document.activeElement;
    const index = active instanceof HTMLElement ? items.indexOf(active) : -1;
    // Unknown position (the dialog itself, the page, or a non-tabbable spot):
    // enter the cycle from the front for Tab and the back for Shift+Tab.
    const next =
      index === -1
        ? event.shiftKey
          ? items.length - 1
          : 0
        : (index + (event.shiftKey ? -1 : 1) + items.length) % items.length;
    event.preventDefault();
    items[next]?.focus();
  }

  function handleKeydown(event: KeyboardEvent): void {
    if (!open) return;
    if (event.key === 'Escape') onclose?.();
    else if (event.key === 'Tab') trapTab(event);
  }

  function handleBackdropClick(event: MouseEvent): void {
    if (event.target === event.currentTarget) onclose?.();
  }

  let dialogClass = $derived(
    ['ra-modal w-full max-w-lg', className].filter(Boolean).join(' '),
  );
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
  <!-- Backdrop is --ra-canvas-0 (#120A1C) at 70% opacity: rgb(18 10 28 / 0.7).
       Escape is handled globally in svelte:window; the backdrop click is
       pointer-only. Rest props land on the dialog element: it is the modal's
       semantic surface, so consumer ids and aria-* belong there. -->
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <div
    class="ra-modal-backdrop fixed inset-0 z-40 flex items-center justify-center p-4"
    style="background-color: rgb(18 10 28 / 0.7);"
    role="presentation"
    onclick={handleBackdropClick}
  >
    <div
      {...rest}
      class={dialogClass}
      role="dialog"
      aria-modal="true"
      aria-label={title}
      tabindex="-1"
      bind:this={dialog}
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

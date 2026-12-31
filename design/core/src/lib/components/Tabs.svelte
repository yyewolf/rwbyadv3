<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';

  interface TabItem {
    id: string;
    label: string;
  }

  interface Props extends Omit<HTMLAttributes<HTMLDivElement>, 'children'> {
    items: TabItem[];
    value: string;
    /** Optional panel content; rendered inside the selected tab's panel. */
    children?: Snippet<[TabItem]>;
  }

  let { items, value = $bindable(''), children, class: className, ...rest }: Props = $props();

  // Per-instance prefix so ids are unique even with several Tabs on a page.
  const uid = $props.id();

  function tabId(id: string): string {
    return `${uid}-tab-${id}`;
  }

  function panelId(id: string): string {
    return `${uid}-panel-${id}`;
  }

  let buttons = $state<HTMLButtonElement[]>([]);

  // More tabs than fit scroll sideways inside the row.
  let tablistClass = $derived(
    ['ra-tabs flex items-end gap-1 overflow-x-auto border-b border-line [scrollbar-width:none]', className]
      .filter(Boolean)
      .join(' '),
  );

  function select(id: string): void {
    value = id;
  }

  // Roving tabindex per the WAI-ARIA tabs pattern: ArrowLeft/ArrowRight (and
  // Home/End) move selection, and focus follows selection.
  function handleKeydown(event: KeyboardEvent, index: number): void {
    let next: number;
    if (event.key === 'ArrowRight') next = index + 1;
    else if (event.key === 'ArrowLeft') next = index - 1;
    else if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = items.length - 1;
    else return;

    event.preventDefault();
    const clamped = Math.max(0, Math.min(items.length - 1, next));
    const item = items[clamped];
    if (!item) return;

    value = item.id;
    buttons[clamped]?.focus();
  }
</script>

<div {...rest} class={tablistClass} role="tablist">
  {#each items as item, i (item.id)}
    <button
      type="button"
      id={tabId(item.id)}
      role="tab"
      aria-controls={panelId(item.id)}
      aria-selected={value === item.id}
      tabindex={value === item.id ? 0 : -1}
      class="ra-tab shrink-0 whitespace-nowrap font-display text-sm font-semibold tracking-wide border-b-2 px-3 pb-2 pt-1.5 cursor-pointer transition-colors duration-150 ease-[var(--ra-ease-out)]"
      style={
        value === item.id
          ? 'border-bottom-color: var(--ra-torch); color: var(--ra-torch-bright);'
          : 'border-bottom-color: transparent; color: var(--ra-ink-lo);'
      }
      onclick={() => select(item.id)}
      onkeydown={(event) => handleKeydown(event, i)}
      bind:this={buttons[i]}
    >
      {item.label}
    </button>
  {/each}
</div>

{#each items as item (item.id)}
  {#if value === item.id}
    <div id={panelId(item.id)} role="tabpanel" aria-labelledby={tabId(item.id)}>
      {#if children}{@render children(item)}{/if}
    </div>
  {/if}
{/each}

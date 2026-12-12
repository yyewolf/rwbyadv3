<script lang="ts">
  interface Props {
    items: { id: string; label: string }[];
    value: string;
  }

  let { items, value = $bindable('') }: Props = $props();

  let buttons = $state<HTMLButtonElement[]>([]);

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

<div class="ra-tabs flex items-end gap-1 border-b border-line" role="tablist">
  {#each items as item, i (item.id)}
    <button
      type="button"
      role="tab"
      aria-selected={value === item.id}
      tabindex={value === item.id ? 0 : -1}
      class="ra-tab font-display text-sm font-semibold uppercase tracking-wider border-b-2 px-3 pb-2 pt-1.5 cursor-pointer transition-colors duration-150 ease-[var(--ra-ease-out)]"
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

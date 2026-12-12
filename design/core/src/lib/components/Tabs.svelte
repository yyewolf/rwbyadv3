<script lang="ts">
  interface Props {
    items: { id: string; label: string }[];
    value: string;
  }

  let { items, value = $bindable('') }: Props = $props();

  function select(id: string): void {
    value = id;
  }
</script>

<div class="ra-tabs flex items-end gap-1 border-b border-line" role="tablist">
  {#each items as item (item.id)}
    <button
      type="button"
      role="tab"
      aria-selected={value === item.id}
      class="ra-tab font-display text-sm font-semibold uppercase tracking-wider border-b-2 px-3 pb-2 pt-1.5 cursor-pointer transition-colors duration-150 ease-[var(--ra-ease-out)]"
      style={
        value === item.id
          ? 'border-bottom-color: var(--ra-torch); color: var(--ra-torch-bright);'
          : 'border-bottom-color: transparent; color: var(--ra-ink-lo);'
      }
      onclick={() => select(item.id)}
    >
      {item.label}
    </button>
  {/each}
</div>

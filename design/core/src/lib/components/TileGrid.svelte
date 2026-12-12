<script lang="ts">
  interface Props {
    cols: number;
    rows: number;
    tiles?: (string | null)[];
  }

  let { cols, rows, tiles }: Props = $props();

  let cells = $derived(
    Array.from({ length: cols * rows }, (_, index) => tiles?.[index] ?? null),
  );
</script>

<div
  class="ra-tilegrid grid gap-1"
  style="grid-template-columns: repeat({cols}, 1fr);"
>
  {#each cells as tile, index (index)}
    <div
      class="ra-tilegrid-cell aspect-square rounded-[var(--ra-radius-sm)] border"
      style="background-color: var(--ra-canvas-0); border-color: var(--ra-line);"
    >
      {#if tile}
        <img
          class="ra-tilegrid-tile h-full w-full object-contain"
          src={tile}
          alt=""
        />
      {/if}
    </div>
  {/each}
</div>

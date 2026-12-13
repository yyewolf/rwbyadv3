<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';

  interface Props extends HTMLAttributes<HTMLElement> {
    cols: number;
    rows: number;
    tiles?: (string | null)[];
    /** Index of the cell the player stands on; it gets the torch ring. */
    current?: number;
  }

  let { cols, rows, tiles, current, class: className, style: styleAttr, ...rest }: Props = $props();

  let cells = $derived(
    Array.from({ length: cols * rows }, (_, index) => tiles?.[index] ?? null),
  );

  // v1's board: light tiles laid on the dungeon purple (canvas-4, #392258).
  // Explored cells are parchment and the tile art multiplies into them, so
  // v1's white-backed icons sit flush; unexplored (null) cells are fog.
  const EXPLORED =
    'background-color: var(--ra-parchment); border-color: color-mix(in oklab, var(--ra-parchment-ink) 25%, var(--ra-parchment));';
  const VOID = 'background-color: var(--ra-canvas-0); border-color: var(--ra-canvas-3);';
  const CURRENT =
    ' outline: 2px solid var(--ra-torch); outline-offset: 1px; box-shadow: 0 0 16px 3px color-mix(in oklab, var(--ra-torch) 55%, transparent);';

  let boardStyle = $derived(
    [
      `grid-template-columns: repeat(${cols}, 1fr); background-color: var(--ra-canvas-4);`,
      styleAttr,
    ]
      .filter(Boolean)
      .join(' '),
  );

  let boardClass = $derived(
    [
      'ra-tilegrid grid gap-1 rounded-[var(--ra-radius-md)] p-1.5',
      className,
    ]
      .filter(Boolean)
      .join(' '),
  );
</script>

<div {...rest} class={boardClass} style={boardStyle}>
  {#each cells as tile, index (index)}
    <div
      class="ra-tilegrid-cell flex aspect-square items-center justify-center overflow-hidden rounded-[var(--ra-radius-sm)] border"
      class:ra-tilegrid-current={index === current}
      style={(tile ? EXPLORED : VOID) + (index === current ? CURRENT : '')}
      aria-current={index === current ? 'location' : undefined}
    >
      {#if tile}
        <img class="ra-tilegrid-tile h-full w-full object-contain mix-blend-multiply" src={tile} alt="" />
      {/if}
    </div>
  {/each}
</div>

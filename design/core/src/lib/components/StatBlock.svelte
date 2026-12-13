<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';

  interface Props extends HTMLAttributes<HTMLElement> {
    label: string;
    value: string | number;
    icon?: string;
  }

  let { label, value, icon, class: className, ...rest }: Props = $props();

  let rootClass = $derived(
    ['ra-statblock flex items-center gap-2.5 font-body', className]
      .filter(Boolean)
      .join(' '),
  );
</script>

<div {...rest} class={rootClass}>
  {#if icon}
    <span class="ra-statblock-icon text-lg leading-none" aria-hidden="true">
      {icon}
    </span>
  {/if}
  <div class="flex min-w-0 flex-col gap-0.5">
    <span
      class="ra-statblock-label font-display text-xs font-semibold uppercase tracking-wider text-ink-lo"
    >
      {label}
    </span>
    <span
      class="ra-statblock-value font-mono text-sm font-semibold tabular-nums text-ink-hi"
    >
      {value}
    </span>
  </div>
</div>

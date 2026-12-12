<script lang="ts">
  interface Props {
    label: string;
    value: string | number;
    icon?: string;
  }

  let { label, value, icon }: Props = $props();
</script>

<div class="ra-statblock flex items-center gap-2.5 font-body">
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

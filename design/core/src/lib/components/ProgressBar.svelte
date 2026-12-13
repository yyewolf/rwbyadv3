<script lang="ts">
  interface Props {
    value: number;
    max: number;
    variant?: 'health' | 'lien' | 'xp';
    ariaLabel?: string;
  }

  let { value, max, variant = 'health', ariaLabel }: Props = $props();

  type Variant = NonNullable<Props['variant']>;

  const FILL_COLORS: Record<Variant, string> = {
    health: 'var(--ra-team-red)',
    lien: 'var(--ra-torch)',
    xp: 'var(--ra-grimm-sparse-bright)',
  };

  let clampedValue = $derived(Math.max(0, Math.min(max, value)));

  let percent = $derived(
    max > 0 ? Math.min(100, Math.max(0, (value / max) * 100)) : 0,
  );

  let fillStyle = $derived(
    `width: ${percent}%; background-color: ${FILL_COLORS[variant]};`,
  );

  let barClass = $derived(
    `ra-progressbar ra-progressbar-${variant} h-2 w-full overflow-hidden rounded-[var(--ra-radius-md)]`,
  );

  let fillClass = $derived(
    'ra-progressbar-fill h-full rounded-[var(--ra-radius-md)] transition-[width] duration-150 ease-[var(--ra-ease-out)]',
  );
  // An invalid max (<= 0) makes the aria-value* attributes meaningless, so
  // they are omitted entirely instead of exposing bogus bounds.
  let valueAttrs = $derived(
    max > 0
      ? { 'aria-valuemin': 0, 'aria-valuemax': max, 'aria-valuenow': clampedValue }
      : {},
  );
</script>

<div
  class={barClass}
  style="background-color: var(--ra-canvas-0);"
  role="progressbar"
  {...valueAttrs}
  aria-label={ariaLabel}
>
  <div class={fillClass} style={fillStyle}></div>
</div>

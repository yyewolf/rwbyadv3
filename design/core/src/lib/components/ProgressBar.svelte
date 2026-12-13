<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';

  interface Props extends HTMLAttributes<HTMLDivElement> {
    value: number;
    max: number;
    variant?: 'health' | 'lien' | 'xp';
    ariaLabel?: string;
  }

  let {
    value,
    max,
    variant = 'health',
    ariaLabel,
    'aria-label': ariaLabelRest,
    class: className,
    style: styleAttr,
    ...rest
  }: Props = $props();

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
    [
      `ra-progressbar ra-progressbar-${variant} h-2 w-full overflow-hidden rounded-[var(--ra-radius-md)]`,
      className,
    ]
      .filter(Boolean)
      .join(' '),
  );

  let trackStyle = $derived(
    [
      'background-color: var(--ra-canvas-0);',
      styleAttr,
    ]
      .filter(Boolean)
      .join(' '),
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

  // The ariaLabel prop wins; rest (aria-label/aria-labelledby) makes the bar
  // labelable for consumers that never set the prop.
  let labelAttr = $derived(ariaLabel ?? ariaLabelRest);
</script>

<div
  {...rest}
  class={barClass}
  style={trackStyle}
  role="progressbar"
  {...valueAttrs}
  aria-label={labelAttr}
>
  <div class={fillClass} style={fillStyle}></div>
</div>

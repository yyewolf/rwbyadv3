<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';

  import { formatLien, formatLienCompact } from '../lien.js';

  interface Props extends HTMLAttributes<HTMLElement> {
    amount: number;
    size?: 'sm' | 'md' | 'lg';
    // compact minifies to three significant figures from 10K up, with the
    // full amount as a tooltip; the default always shows it exactly.
    compact?: boolean;
  }

  let { amount, size = 'md', compact = false, class: className, ...rest }: Props = $props();

  type Size = NonNullable<Props['size']>;

  const SIZE_CLASSES: Record<Size, string> = {
    sm: 'text-xs',
    md: 'text-sm',
    lg: 'text-base',
  };

  let display = $derived(compact ? formatLienCompact(amount) : formatLien(amount));
  let full = $derived(formatLien(amount));

  let amountClass = $derived(
    [
      `ra-lien ra-lien-${size} font-mono font-semibold tabular-nums text-torch`,
      SIZE_CLASSES[size],
      className,
    ]
      .filter(Boolean)
      .join(' '),
  );
</script>

<span {...rest} class={amountClass} title={compact ? full : undefined} aria-label={compact ? full : undefined}>{display}</span>

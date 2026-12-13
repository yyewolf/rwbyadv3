<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';

  import { formatLien } from '../lien.js';

  interface Props extends HTMLAttributes<HTMLElement> {
    amount: number;
    size?: 'sm' | 'md' | 'lg';
  }

  let { amount, size = 'md', class: className, ...rest }: Props = $props();

  type Size = NonNullable<Props['size']>;

  const SIZE_CLASSES: Record<Size, string> = {
    sm: 'text-xs',
    md: 'text-sm',
    lg: 'text-base',
  };

  let display = $derived(formatLien(amount));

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

<span {...rest} class={amountClass}>{display}</span>

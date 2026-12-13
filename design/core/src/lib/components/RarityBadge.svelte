<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';

  import { tierLabelToken, tierName, tierToken } from '../rarity.js';

  interface Props extends HTMLAttributes<HTMLElement> {
    rarity: number;
    grimm?: boolean;
  }

  let { rarity, grimm = false, class: className, style: styleAttr, ...rest }: Props = $props();

  let token = $derived(tierToken(rarity, grimm));
  let label = $derived(tierName(rarity, grimm));

  let badgeStyle = $derived(
    [
      `color: var(${tierLabelToken(rarity, grimm)}); background-color: color-mix(in oklab, var(${token}-dim) 60%, transparent); border-color: var(${token});`,
      styleAttr,
    ]
      .filter(Boolean)
      .join(' '),
  );

  let badgeClass = $derived(
    [
      `ra-badge ${grimm ? 'ra-badge-grimm' : 'ra-badge-char'} inline-flex items-center rounded-full border px-2.5 py-0.5 font-display text-xs font-semibold uppercase tracking-wider`,
      className,
    ]
      .filter(Boolean)
      .join(' '),
  );
</script>

<span {...rest} class={badgeClass} style={badgeStyle}>{label}</span>

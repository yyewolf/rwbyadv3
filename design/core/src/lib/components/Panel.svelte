<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';

  import { tierToken } from '../rarity.js';

  interface Props extends HTMLAttributes<HTMLElement> {
    variant?: 'stone' | 'void' | 'parchment';
    rarity?: number;
    header?: Snippet;
    children: Snippet;
  }

  let {
    variant = 'stone',
    rarity,
    header,
    children,
    class: className,
    style: styleAttr,
    ...rest
  }: Props = $props();

  type Variant = NonNullable<Props['variant']>;

  const VARIANT_STYLES: Record<Variant, string> = {
    stone: '',
    void: 'background-color: var(--ra-canvas-0); border-color: var(--ra-line);',
    parchment:
      'background-color: var(--ra-parchment); color: var(--ra-parchment-ink); border-color: var(--ra-parchment-ink);',
  };

  let rarityStyle = $derived(
    rarity == null
      ? ''
      : // The bot's embed: a solid tier-colored bar on the left edge, with the
        // other edges tinted toward the tier and a faint tier-tinted ambient
        // shadow behind it. Cards keep the full glow; panels stay quiet.
        `border-color: color-mix(in oklab, var(${tierToken(rarity)}) 40%, var(--ra-line)); border-left: 4px solid var(${tierToken(rarity)}); box-shadow: 0 0 14px -6px color-mix(in oklab, var(${tierToken(rarity)}-dim) 60%, transparent);`,
  );

  let panelStyle = $derived(
    [VARIANT_STYLES[variant] + rarityStyle, styleAttr].filter(Boolean).join(' '),
  );

  let panelClass = $derived(
    [
      'ra-panel',
      `ra-panel-${variant}`,
      'rounded-[var(--ra-radius-lg)] border p-5 font-body',
      className,
    ]
      .filter(Boolean)
      .join(' '),
  );
</script>

<section {...rest} class={panelClass} style={panelStyle}>
  {#if header}
    <header
      class="ra-panel-header mb-4 font-display text-lg font-semibold leading-tight"
    >
      {@render header()}
    </header>
  {/if}
  {@render children()}
</section>

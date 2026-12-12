<script lang="ts">
  import type { Snippet } from 'svelte';

  import { tierToken } from '../rarity.js';

  interface Props {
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
      : `border-color: var(${tierToken(rarity)}); box-shadow: var(${tierToken(rarity)}-glow);`,
  );

  let panelStyle = $derived(VARIANT_STYLES[variant] + rarityStyle);

  let panelClass = $derived(
    [
      'ra-panel',
      `ra-panel-${variant}`,
      'rounded-[var(--ra-radius-lg)] border p-5 font-body',
    ].join(' '),
  );
</script>

<section class={panelClass} style={panelStyle}>
  {#if header}
    <header
      class="ra-panel-header mb-3 font-display text-sm font-semibold uppercase tracking-wider"
    >
      {@render header()}
    </header>
  {/if}
  {@render children()}
</section>

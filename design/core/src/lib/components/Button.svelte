<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  import { tierToken } from '../rarity.js';

  interface Props extends HTMLButtonAttributes {
    variant?: 'primary' | 'ghost' | 'danger';
    rarity?: number;
    size?: 'sm' | 'md' | 'lg';
    type?: 'button' | 'submit';
    onclick?: (event: MouseEvent) => void;
    disabled?: boolean;
    /** Renders a link styled as the button, for actions that navigate. */
    href?: string;
    target?: string;
    rel?: string;
    children: Snippet;
  }

  let {
    variant = 'primary',
    rarity,
    size = 'md',
    type = 'button',
    onclick,
    disabled,
    href,
    target,
    rel,
    children,
    class: className,
    style: styleAttr,
    ...rest
  }: Props = $props();

  type Variant = NonNullable<Props['variant']>;
  type Size = NonNullable<Props['size']>;

  const SIZE_CLASSES: Record<Size, string> = {
    sm: 'px-3 py-1.5 text-xs',
    md: 'px-4 py-2 text-sm',
    lg: 'px-6 py-2.5 text-base',
  };

  const VARIANT_STYLES: Record<Variant, string> = {
    primary:
      'background-image: linear-gradient(180deg, var(--ra-torch-bright), var(--ra-torch) 55%, var(--ra-torch-dim)); color: var(--ra-canvas-0); border-color: var(--ra-torch-dim);',
    ghost:
      'background-color: var(--ra-surface); color: var(--ra-ink); border-color: var(--ra-line);',
    danger:
      'background-color: var(--ra-danger); color: var(--ra-ink-hi); border-color: var(--ra-danger);',
  };

  let rarityStyle = $derived(
    rarity == null
      ? ''
      : // Idle rarity buttons stay dark; the hover rule lights the wired glow.
        `border-color: var(${tierToken(rarity)}); --ra-btn-glow: var(${tierToken(rarity)}-glow);`,
  );

  let buttonStyle = $derived(
    [VARIANT_STYLES[variant] + rarityStyle, styleAttr].filter(Boolean).join(' '),
  );

  let buttonClass = $derived(
    [
      'ra-btn',
      `ra-btn-${variant}`,
      rarity == null ? '' : 'ra-btn-rarity',
      `ra-btn-${size}`,
      SIZE_CLASSES[size],
      'font-display font-semibold uppercase tracking-wider border rounded-[var(--ra-radius-md)] cursor-pointer select-none transition duration-150 ease-[var(--ra-ease-out)] enabled:hover:brightness-110 enabled:active:translate-y-px disabled:cursor-not-allowed disabled:opacity-45 disabled:saturate-50',
      // Links have no :enabled state, so they take the hover and press plainly.
      href == null ? '' : 'inline-flex items-center justify-center hover:brightness-110 active:translate-y-px',
      className,
    ]
      .filter(Boolean)
      .join(' '),
  );
</script>

{#if href != null}
  <a {href} {target} {rel} class={buttonClass} style={buttonStyle}>
    {@render children()}
  </a>
{:else}
  <button {...rest} {type} {onclick} {disabled} class={buttonClass} style={buttonStyle}>
    {@render children()}
  </button>
{/if}

<style>
  .ra-btn-rarity:not(:disabled):hover {
    box-shadow: var(--ra-btn-glow);
  }
</style>

<script lang="ts" generics="T">
  import type { Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';

  // A hand of cards: the cards overlap and tilt out from the middle, the
  // outer ones dropping lower, as if held in one hand. On arrival they are
  // dealt in from below, left to right, unless the player prefers reduced
  // motion. Pointing at a card (or focusing inside it) pulls it to the
  // front, so what its neighbour covers can still be read. The caller
  // renders each card; the fan only places them.
  //
  // Overlap is the CSS variable --ra-fan-overlap (px each card gives up on
  // each side), so a page can tighten the hand on narrow screens without a
  // prop per breakpoint.

  interface Props extends HTMLAttributes<HTMLDivElement> {
    items: T[];
    /** Renders one card of the hand. */
    card: Snippet<[T, number]>;
    /** Tilt between neighbouring cards, in degrees. */
    tilt?: number;
    /** How far the outer cards drop, in px per step from the middle,
     * squared so the hand curves. */
    drop?: number;
  }

  let { items, card, tilt = 6, drop = 6, class: className, style: styleAttr, ...rest }: Props = $props();

  // Position from the middle of the hand: -1.5, -0.5, 0.5, 1.5 for four.
  const offset = (i: number) => i - (items.length - 1) / 2;
</script>

<div
  class={['ra-fan', className]}
  style={[`--ra-fan-tilt: ${tilt}deg; --ra-fan-drop: ${drop}px`, styleAttr].filter(Boolean).join('; ')}
  {...rest}
>
  {#each items as item, i (i)}
    <div class="ra-fan-slot" style="--i: {offset(i)}; --n: {i}">
      {@render card(item, i)}
    </div>
  {/each}
</div>

<style>
  .ra-fan {
    display: flex;
    justify-content: center;
    align-items: flex-start;
  }

  .ra-fan-slot {
    margin-inline: calc(var(--ra-fan-overlap, 12px) * -1);
    transform: rotate(calc(var(--i) * var(--ra-fan-tilt)))
      translateY(calc(var(--i) * var(--i) * var(--ra-fan-drop)));
  }

  .ra-fan-slot:hover,
  .ra-fan-slot:focus-within {
    z-index: 1;
    translate: 0 -12px;
  }

  @media (prefers-reduced-motion: no-preference) {
    .ra-fan-slot {
      animation: ra-fan-deal 480ms var(--ra-ease-out) backwards;
      animation-delay: calc(35ms + var(--n) * 70ms);
      transition: translate var(--ra-duration-base) var(--ra-ease-out);
    }
  }

  @keyframes ra-fan-deal {
    from {
      opacity: 0;
      transform: translateY(24px);
    }
  }
</style>

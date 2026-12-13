<script lang="ts">
  import type { ComponentProps } from 'svelte';

  import { tierToken } from '../rarity.js';
  import GameCard from './GameCard.svelte';

  type Props = ComponentProps<typeof GameCard> & {
    /** Face up once true. Bindable; set it to deal a card open. */
    revealed?: boolean;
    /** Fires once, when the player turns the card over. */
    onreveal?: () => void;
  };

  let { revealed = $bindable(false), onreveal, ...card }: Props = $props();

  let token = $derived(tierToken(card.rarity, card.grimm ?? false));

  function reveal(): void {
    if (revealed) return;
    revealed = true;
    onreveal?.();
  }

</script>

<!-- The face-down card is covered by a native button (keys and focus come
     free); the card face itself holds a heading, which a button may not
     contain. The button goes away once the card is face up. -->
<div
  class="ra-reveal relative inline-grid"
  class:ra-reveal-open={revealed}
  style="--ra-reveal-color: var({token});"
>
  <div class="ra-reveal-inner">
    <div class="ra-reveal-back rounded-[var(--ra-radius-lg)]" aria-hidden="true">
      <span class="ra-reveal-emblem font-display">◆</span>
    </div>
    <div class="ra-reveal-front" aria-hidden={revealed ? undefined : 'true'}>
      <GameCard {...card} />
    </div>
  </div>
  {#if !revealed}
    <button
      type="button"
      class="ra-reveal-trigger absolute inset-0 z-10 cursor-pointer rounded-[var(--ra-radius-lg)]"
      aria-label="Reveal card"
      onclick={reveal}
    ></button>
  {/if}
</div>

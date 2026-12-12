<script lang="ts">
  import { tierLabelToken, tierToken } from '../rarity.js';

  interface Props {
    icon: string;
    name: string;
    rarity: number;
    grimm?: boolean;
    iv?: number;
    level?: number;
    holo?: boolean;
    size?: 'sm' | 'md' | 'lg';
  }

  let {
    icon,
    name,
    rarity,
    grimm = false,
    iv,
    level,
    holo = false,
    size = 'md',
  }: Props = $props();

  type Size = NonNullable<Props['size']>;

  // The card is the character: the art window takes the full card width, so
  // width sets the portrait size. Glyph size tracks it for emoji fallbacks.
  const SIZE_CLASSES: Record<Size, string> = {
    sm: 'ra-card-sm w-36 p-1.5 text-sm',
    md: 'ra-card-md w-48 p-2 text-base',
    lg: 'ra-card-lg w-64 p-2.5 text-lg',
  };

  const GLYPH_CLASSES: Record<Size, string> = {
    sm: 'text-4xl',
    md: 'text-5xl',
    lg: 'text-6xl',
  };

  let token = $derived(tierToken(rarity, grimm));
  let showHolo = $derived(holo === true || rarity >= 4);

  // Paths and URLs are real artwork; anything else is decorative text (emoji).
  let iconIsImage = $derived(icon.startsWith('/') || icon.startsWith('http'));

  // A 2px tier-gradient frame (border-box layer) around the card body.
  let cardStyle = $derived(
    `border: 2px solid transparent; background: linear-gradient(var(--ra-canvas-1), var(--ra-canvas-1)) padding-box, var(${token}-frame) border-box; box-shadow: var(${token}-glow);`,
  );

  // Without artwork the window glows in the tier's own dim color, so an
  // emoji card still reads as its tier.
  let artStyle = $derived(
    `background: radial-gradient(circle at 50% 38%, color-mix(in oklab, var(${token}-dim) 70%, var(--ra-canvas-2)), var(--ra-canvas-0) 78%); box-shadow: inset 0 0 0 1px color-mix(in oklab, var(${token}) 45%, transparent);`,
  );

  let cardClass = $derived(
    [
      'ra-card',
      `ra-card-${size}`,
      SIZE_CLASSES[size],
      'relative flex flex-col gap-2 rounded-[var(--ra-radius-lg)] font-body text-ink',
    ].join(' '),
  );
</script>

<article class={cardClass} style={cardStyle}>
  <div
    class="ra-card-art ra-card-icon relative flex aspect-square items-center justify-center overflow-hidden rounded-[var(--ra-radius-md)] {GLYPH_CLASSES[
      size
    ]}"
    style={artStyle}
    aria-hidden="true"
  >
    {#if iconIsImage}
      <img class="h-full w-full object-cover" src={icon} alt="" loading="lazy" />
    {:else}
      {icon}
    {/if}
    {#if showHolo}
      <span class="ra-holo pointer-events-none absolute inset-0" aria-hidden="true"></span>
    {/if}
  </div>
  <div class="flex flex-col gap-0.5 px-1 pb-1">
    <h3
      class="ra-card-name truncate font-display font-semibold leading-tight text-ink-hi"
      title={name}
    >
      {name}
    </h3>
    {#if iv != null || level != null}
      <div
        class="ra-card-stats flex items-baseline justify-between gap-2 font-mono text-xs tabular-nums text-ink-lo"
      >
        {#if level != null}<span>LV {level}</span>{/if}
        {#if iv != null}<span style="color: var({tierLabelToken(rarity, grimm)});">IV {iv}%</span>{/if}
      </div>
    {/if}
  </div>
</article>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';

  import { formatEv } from '../ev.js';
  import { tierLabelToken, tierToken } from '../rarity.js';

  interface Props extends HTMLAttributes<HTMLElement> {
    icon: string;
    name: string;
    rarity: number;
    grimm?: boolean;
    iv?: number;
    /** Trained EV, shown next to the IV only when the card has some. */
    ev?: number;
    level?: number;
    holo?: boolean;
    /** The icon is a transparent cutout: the card paints the tier backdrop
     * behind it, a rim light around it and fades its cut-off bottom. */
    cutout?: boolean;
    size?: 'sm' | 'md' | 'lg';
    /** Rendered above the art, inside the card frame: badges, timers. */
    header?: Snippet;
    /** Rendered under the stats, inside the card frame: price, actions. */
    footer?: Snippet;
  }

  let {
    icon,
    name,
    rarity,
    grimm = false,
    iv,
    ev,
    level,
    holo = false,
    cutout = false,
    size = 'md',
    header,
    footer,
    class: className,
    style: styleAttr,
    ...rest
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

  // The art pipeline ships a 256px icon@2x.webp beside every icon.webp. The
  // srcset names both widths and sizes the art window's real width, so hidpi
  // screens pull the sharp variant while 1x screens keep the small thumbnail.
  // The window is the card width minus padding and frame; the sizes assume
  // those default widths, so a caller overriding the width gets a harmless
  // slightly-off hint.
  const ART_SIZES: Record<Size, string> = {
    sm: '128px',
    md: '172px',
    lg: '232px',
  };

  let token = $derived(tierToken(rarity, grimm));
  let showHolo = $derived(holo === true || rarity >= 4);
  // One decimal at most: a precise server float must never stretch the stat row.
  let ivText = $derived(iv == null ? null : iv.toFixed(1));
  // Hidden until the card has some.
  let evText = $derived(ev && ev > 0 ? `EV +${formatEv(ev)}` : null);

  const MAX_TILT_DEG = 6;

  const clampPercent = (value: number) => Math.min(100, Math.max(0, value));
  const fmt = (value: number) => String(Math.round(value * 100) / 100);

  let tilt = $state<{ x: number; y: number } | null>(null);

  let holoVarsStyle = $derived(
    tilt
      ? `--holo-x: ${fmt(tilt.x)}%; --holo-y: ${fmt(tilt.y)}%; --tilt-rot-x: ${fmt(((50 - tilt.y) / 50) * MAX_TILT_DEG)}deg; --tilt-rot-y: ${fmt(((tilt.x - 50) / 50) * MAX_TILT_DEG)}deg;`
      : '',
  );

  function onCardPointerMove(event: PointerEvent) {
    if (event.pointerType === 'touch') return;
    const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;
    tilt = {
      x: clampPercent(((event.clientX - rect.left) / rect.width) * 100),
      y: clampPercent(((event.clientY - rect.top) / rect.height) * 100),
    };
  }

  function onCardPointerLeave() {
    tilt = null;
  }

  // Paths and URLs are real artwork; anything else is decorative text (emoji).
  let iconIsImage = $derived(icon.startsWith('/') || icon.startsWith('http'));

  // Only the CDN thumbnail gets a 2x variant; full art and emoji render as-is.
  let iconSrcSet = $derived.by(() => {
    const thumb = icon.match(/^(.*\/)icon\.webp(\?.*)?$/);
    if (!thumb) return undefined;
    return `${icon} 128w, ${thumb[1]}icon@2x.webp${thumb[2] ?? ''} 256w`;
  });

  // A 2px tier-gradient frame (border-box layer) around the card body.
  let cardStyle = $derived(
    [
      `border: 2px solid transparent; background: linear-gradient(var(--ra-canvas-1), var(--ra-canvas-1)) padding-box, var(${token}-frame) border-box; box-shadow: var(${token}-glow); ${holoVarsStyle}`,
      styleAttr,
    ]
      .filter(Boolean)
      .join(' '),
  );

  // Without artwork the window glows in the tier's own dim color, so an
  // emoji card still reads as its tier. A cutout stands in that same light;
  // the tier color also feeds its rim (see .ra-card-cutout).
  let artStyle = $derived(
    `--ra-card-tier: var(${token}); background: radial-gradient(circle at 50% 38%, color-mix(in oklab, var(${token}-dim) 70%, var(--ra-canvas-2)), var(--ra-canvas-0) 78%); box-shadow: inset 0 0 0 1px color-mix(in oklab, var(${token}) 45%, transparent);`,
  );

  let cardClass = $derived(
    [
      'ra-card',
      `ra-card-${size}`,
      SIZE_CLASSES[size],
      // A fixed-size card: it never shrinks below its width inside flex rows.
      'relative flex shrink-0 flex-col gap-2 rounded-[var(--ra-radius-lg)] font-body text-ink',
      className,
    ]
      .filter(Boolean)
      .join(' '),
  );
</script>

<article
  {...rest}
  class={cardClass}
  style={cardStyle}
  onpointermove={showHolo ? onCardPointerMove : undefined}
  onpointerleave={showHolo ? onCardPointerLeave : undefined}
>
  {#if header}
    <div class="ra-card-header flex items-center justify-between gap-2 px-1">
      {@render header()}
    </div>
  {/if}
  <div
    class="ra-card-art ra-card-icon relative flex aspect-square items-center justify-center overflow-hidden rounded-[var(--ra-radius-md)] {GLYPH_CLASSES[
      size
    ]}"
    style={artStyle}
    aria-hidden="true"
  >
    {#if iconIsImage}
      <img
        class="h-full w-full object-cover {cutout ? 'ra-card-cutout' : ''}"
        src={icon}
        srcset={iconSrcSet}
        sizes={iconSrcSet ? ART_SIZES[size] : undefined}
        alt=""
        loading="lazy"
      />
    {:else}
      {icon}
    {/if}
    {#if showHolo}
      <span class="ra-holo pointer-events-none absolute inset-0" aria-hidden="true"></span>
    {/if}
  </div>
  <div class="flex min-w-0 flex-col gap-0.5 px-1 pb-1">
    <h3
      class="ra-card-name truncate font-display font-semibold leading-tight text-ink-hi"
      title={name}
    >
      {name}
    </h3>
    {#if ivText != null || level != null}
      <div
        class="ra-card-stats flex min-w-0 items-baseline justify-between gap-2 overflow-hidden whitespace-nowrap font-mono text-xs tabular-nums text-ink-lo"
      >
        {#if level != null}<span class="shrink-0">LV {level}</span>{/if}
        {#if ivText != null}
          <!-- The EV sits beside the IV, or under it when the card is too narrow. -->
          <span
            class="flex min-w-0 flex-wrap justify-end gap-x-2"
            style="color: var({tierLabelToken(rarity, grimm)});"
          >
            <span>IV {ivText}%</span>
            {#if evText}<span>{evText}</span>{/if}
          </span>
        {/if}
      </div>
    {/if}
  </div>
  {#if footer}
    <div class="ra-card-footer mt-auto px-1 pb-1">
      {@render footer()}
    </div>
  {/if}
</article>

<script lang="ts">
  import { tierToken } from '../rarity.js';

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

  const SIZE_CLASSES: Record<Size, string> = {
    sm: 'ra-card-sm w-40 p-3 text-sm',
    md: 'ra-card-md w-56 p-4 text-base',
    lg: 'ra-card-lg w-72 p-5 text-lg',
  };

  let token = $derived(tierToken(rarity, grimm));
  let showHolo = $derived(holo === true || rarity >= 4);

  // Paths and URLs are real artwork; anything else is decorative text (emoji).
  let iconIsImage = $derived(icon.startsWith('/') || icon.startsWith('http'));

  let cardStyle = $derived(
    `border: 1px solid transparent; background: linear-gradient(var(--ra-canvas-1), var(--ra-canvas-1)) padding-box, var(${token}-frame) border-box; box-shadow: var(${token}-glow);`,
  );

  const HOLO_STYLE =
    'background-image: linear-gradient(115deg, transparent 30%, color-mix(in oklab, var(--ra-ink-hi) 25%, transparent) 45%, color-mix(in oklab, var(--ra-ink-hi) 45%, transparent) 50%, color-mix(in oklab, var(--ra-ink-hi) 25%, transparent) 55%, transparent 70%); background-size: 200% 100%; animation: holo-shimmer 2.8s linear infinite;';

  let cardClass = $derived(
    [
      'ra-card',
      `ra-card-${size}`,
      SIZE_CLASSES[size],
      'relative flex flex-col gap-2 overflow-hidden rounded-[var(--ra-radius-lg)] font-body text-ink',
    ].join(' '),
  );
</script>

<article class={cardClass} style={cardStyle}>
  <div
    class="ra-card-icon flex items-center justify-center py-2 text-center text-4xl"
    aria-hidden="true"
  >
    {#if iconIsImage}
      <img class="h-10 w-10 object-contain" src={icon} alt="" />
    {:else}
      {icon}
    {/if}
  </div>
  <h3
    class="ra-card-name text-center font-display font-semibold uppercase tracking-wider text-ink-hi"
  >
    {name}
  </h3>
  {#if iv != null || level != null}
    <div
      class="ra-card-stats flex items-baseline justify-between gap-2 font-mono text-xs text-ink-lo"
    >
      {#if level != null}<span>LV {level}</span>{/if}
      {#if iv != null}<span>IV {iv}%</span>{/if}
    </div>
  {/if}
  {#if showHolo}
    <span
      class="ra-holo pointer-events-none absolute inset-0"
      style={HOLO_STYLE}
      aria-hidden="true"
    ></span>
  {/if}
</article>

<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';

  interface Props extends HTMLAttributes<HTMLElement> {
    label?: string;
    error?: string;
    type?: string;
    value: string;
    placeholder?: string;
    /** Which keyboard a phone shows, e.g. "numeric". */
    inputmode?: HTMLAttributes<HTMLElement>['inputmode'];
  }

  let {
    label,
    error,
    type = 'text',
    value = $bindable(''),
    placeholder,
    inputmode,
    class: className,
    ...rest
  }: Props = $props();

  const id = $props.id();
  const errorId = `${id}-error`;

  function handleInput(event: Event): void {
    value = (event.currentTarget as HTMLInputElement).value;
  }

  let wrapperClass = $derived(
    ['ra-input flex flex-col gap-1.5', className].filter(Boolean).join(' '),
  );
</script>

<!-- Rest props land on the wrapper: it is the component's root element. The
     field keeps its generated id for the label association. -->
<div {...rest} class={wrapperClass}>
  {#if label}
    <label
      class="ra-input-label font-display text-xs font-semibold uppercase tracking-wider text-ink-lo"
      for={id}
    >
      {label}
    </label>
  {/if}
  <input
    {id}
    {type}
    {placeholder}
    {inputmode}
    class="ra-input-field font-body w-full rounded-[var(--ra-radius-md)] border bg-surface px-3 py-2 text-sm text-ink placeholder:text-ink-faint transition-colors duration-150 ease-[var(--ra-ease-out)]"
    class:ra-input-invalid={Boolean(error)}
    aria-invalid={error ? 'true' : undefined}
    aria-describedby={error ? errorId : undefined}
    {value}
    oninput={handleInput}
  />
  {#if error}
    <p id={errorId} class="ra-input-error text-xs" style="color: var(--ra-danger);">
      {error}
    </p>
  {/if}
</div>

<style>
  /* Border color lives on the hook classes: one clean source for the
     invalid state, styled with tokens. */
  .ra-input-field {
    border-color: var(--ra-line);
  }

  .ra-input-invalid {
    border-color: var(--ra-danger);
  }
</style>

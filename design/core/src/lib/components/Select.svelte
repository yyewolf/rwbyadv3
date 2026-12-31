<!--
  A labelled native select, the sibling of Input: same label, field and error
  states. Native on purpose, for type-ahead over long lists and the phone's own
  picker.
-->
<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';

  interface Option {
    value: string;
    label: string;
  }

  interface Props extends HTMLAttributes<HTMLElement> {
    label?: string;
    error?: string;
    options: Option[];
    value: string;
    disabled?: boolean;
  }

  let {
    label,
    error,
    options,
    value = $bindable(''),
    disabled,
    class: className,
    ...rest
  }: Props = $props();

  const id = $props.id();
  const errorId = `${id}-error`;

  let wrapperClass = $derived(
    ['ra-select flex flex-col gap-1.5', className].filter(Boolean).join(' '),
  );
</script>

<!-- Rest props land on the wrapper, like Input's. -->
<div {...rest} class={wrapperClass}>
  {#if label}
    <label
      class="ra-select-label font-display text-xs font-semibold uppercase tracking-wider text-ink-lo"
      for={id}
    >
      {label}
    </label>
  {/if}
  <select
    {id}
    {disabled}
    class="ra-select-field font-body w-full rounded-[var(--ra-radius-md)] border bg-surface py-2 pl-3 pr-8 text-sm text-ink transition-colors duration-150 ease-[var(--ra-ease-out)] disabled:cursor-not-allowed disabled:opacity-45"
    class:ra-select-invalid={Boolean(error)}
    aria-invalid={error ? 'true' : undefined}
    aria-describedby={error ? errorId : undefined}
    bind:value
  >
    {#each options as option (option.value)}
      <option value={option.value}>{option.label}</option>
    {/each}
  </select>
  {#if error}
    <p id={errorId} class="ra-select-error text-xs" style="color: var(--ra-danger);">
      {error}
    </p>
  {/if}
</div>

<style>
  .ra-select-field {
    border-color: var(--ra-line);
  }

  .ra-select-invalid {
    border-color: var(--ra-danger);
  }
</style>

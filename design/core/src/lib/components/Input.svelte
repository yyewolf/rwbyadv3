<script lang="ts">
  interface Props {
    label?: string;
    error?: string;
    type?: string;
    value: string;
  }

  let { label, error, type = 'text', value = $bindable('') }: Props = $props();

  const id = $props.id();
  const errorId = `${id}-error`;

  function handleInput(event: Event): void {
    value = (event.currentTarget as HTMLInputElement).value;
  }
</script>

<div class="ra-input flex flex-col gap-1.5">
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

/**
 * Wraps plain props in a Svelte 5 `$state` proxy so that components receiving
 * them treat `$bindable` props as real two-way bindings: reads are tracked and
 * writes flow back into the proxy (svelte's `mount` detects the state symbol
 * on the props object and wires the write-back setter).
 */
export function bindableProps<T extends Record<string, unknown>>(props: T): T {
  const proxied = $state(props);
  return proxied;
}

/** One link in a TopNav or NavBar. */
export interface NavItem {
  label: string;
  href: string;
  /**
   * How the item claims the current path. `prefix` (the default) keeps a
   * section lit on its drill-down pages; `exact` only lights on the href
   * itself. A root href ("/") always matches exactly, or it would claim
   * every page.
   */
  match?: 'exact' | 'prefix';
  /** Opens in a new tab and never counts as current. */
  external?: boolean;
  /** Small count or tag shown after the label, e.g. unread trades. */
  badge?: string | number;
}

/** Drops query, hash and trailing slash so "/docs/" and "/docs" compare equal. */
export function normalizePath(path: string): string {
  const bare = path.split(/[?#]/, 1)[0] || '/';
  return bare.length > 1 ? bare.replace(/\/+$/, '') || '/' : bare;
}

/** Whether item claims path on its own, before ties with siblings are settled. */
export function navMatches(path: string, item: NavItem): boolean {
  if (item.external) return false;
  const here = normalizePath(path);
  const href = normalizePath(item.href);
  if (href === '/' || item.match === 'exact') return here === href;
  return here === href || here.startsWith(`${href}/`);
}

/**
 * The href of the one item that is current for path, or undefined. The
 * longest matching href wins, so a "/market" home item stays dark while
 * "/market/listings" is the page.
 */
export function activeNavHref(path: string, items: readonly NavItem[]): string | undefined {
  let best: NavItem | undefined;
  for (const item of items) {
    if (!navMatches(path, item)) continue;
    if (!best || normalizePath(item.href).length > normalizePath(best.href).length) best = item;
  }
  return best?.href;
}

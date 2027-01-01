import type { PaginatedResponse } from '../types';

/**
 * A search read page by page, for an endless grid. A new search replaces the
 * items; an answer to an older one is dropped.
 */
export class PagedSearch<T extends { id: string }, S> {
	items = $state.raw<T[]>([]);
	loading = $state(false);
	hasNext = $state(false);
	error = $state<string | null>(null);

	#fetch: (search: S, page: number) => Promise<PaginatedResponse<T>>;
	#search: S | undefined;
	#page = 0;
	#request = 0;

	constructor(fetch: (search: S, page: number) => Promise<PaginatedResponse<T>>) {
		this.#fetch = fetch;
	}

	/** Starts a search over from its first page. */
	start(search: S): Promise<void> {
		this.#search = search;
		return this.#load(search, 1);
	}

	/** Adds the next page, unless one is loading or there is none. */
	more = async (): Promise<void> => {
		if (this.loading || !this.hasNext || this.#search === undefined) return;
		await this.#load(this.#search, this.#page + 1);
	};

	async #load(search: S, page: number): Promise<void> {
		const request = ++this.#request;
		this.loading = true;
		this.error = null;
		try {
			const res = await this.#fetch(search, page);
			if (request !== this.#request) return;

			const found = res.data ?? [];
			if (page === 1) {
				this.items = found;
			} else {
				// A sale added or ended since the last page shifts the next one,
				// which can then repeat an item.
				const seen = new Set(this.items.map((item) => item.id));
				this.items = [...this.items, ...found.filter((item) => !seen.has(item.id))];
			}
			this.#page = page;
			this.hasNext = res.pagination.has_next;
		} catch (err) {
			if (request !== this.#request) return;
			this.error = err instanceof Error ? err.message : 'Something went wrong. Try again.';
		}
		this.loading = false;
	}
}

import type { Response } from '../types';
import type { Range } from './api';

/** One monitoring page's figures over the range its picker chose. */
export class RangeStats<T> {
	range = $state<Range>('30d');
	data = $state.raw<T | null>(null);
	error = $state<string | null>(null);

	#get: (range: Range) => Promise<Response<T>>;
	#failure: string;
	#request = 0;

	/** failure is the error shown when the server gives none. */
	constructor(get: (range: Range) => Promise<Response<T>>, failure: string) {
		this.#get = get;
		this.#failure = failure;
	}

	load = async (range: Range = this.range): Promise<void> => {
		this.range = range;
		this.error = null;
		// Only the newest click may apply its answer, so fast range switches
		// never race.
		const request = ++this.#request;
		const res = await this.#get(range);
		if (request !== this.#request) return;

		if (res.meta?.success === true) {
			this.data = res.data;
		} else {
			// The old figures stay visible under the error until a retry lands.
			this.error = res.error?.message ?? this.#failure;
		}
	};
}

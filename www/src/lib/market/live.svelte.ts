import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import type { Auction, AuctionBid, Listing } from '../types';
import { notifyError } from '../stores/notificationStore';

const RETRY_MS = 1000;
const MAX_RETRIES = 5;

/**
 * The market's live feed. The market layout holds the connection; the pages
 * and cards read the state, so none of them subscribes to anything.
 */
class MarketLive {
	/** The newest sales, null until they are known. */
	latestListings = $state.raw<Listing[] | null>(null);
	latestAuctions = $state.raw<Auction[] | null>(null);

	/** The ids of the listings and auctions that ended since the page opened. */
	readonly removed = new SvelteSet<string>();

	/** The bids placed since the page opened, by auction id. */
	readonly bids = new SvelteMap<string, AuctionBid[]>();

	#source: EventSource | null = null;
	#retries = 0;
	#retryTimer: ReturnType<typeof setTimeout> | undefined;

	/** Opens the feed and answers the function that closes it. */
	connect(): () => void {
		this.#open();
		return () => {
			clearTimeout(this.#retryTimer);
			this.#source?.close();
			this.#source = null;
			this.#retries = 0;
		};
	}

	#open(): void {
		const source = new EventSource('/apis/market/sse');
		this.#source = source;

		source.onopen = () => (this.#retries = 0);
		source.onerror = () => {
			// The browser reopens a dropped stream by itself. It gives up when
			// the server answers an error, as it does during a deploy.
			if (source.readyState === EventSource.CLOSED) this.#retry();
		};

		source.addEventListener('latest_listings', (e) => {
			this.latestListings = JSON.parse(e.data);
		});
		source.addEventListener('latest_auctions', (e) => {
			this.latestAuctions = JSON.parse(e.data);
		});
		source.addEventListener('auction_bid', (e) => {
			const bid: AuctionBid = JSON.parse(e.data);
			this.bids.set(bid.auction_id, [bid, ...(this.bids.get(bid.auction_id) ?? [])]);
		});
		// These two carry the bare id.
		source.addEventListener('auction_remove', (e) => this.removed.add(e.data));
		source.addEventListener('listing_remove', (e) => this.removed.add(e.data));
	}

	#retry(): void {
		if (this.#retries >= MAX_RETRIES) {
			notifyError('Connection to market updates lost. Please refresh the page.');
			return;
		}
		this.#retries++;
		this.#retryTimer = setTimeout(() => this.#open(), RETRY_MS * this.#retries);
	}
}

export const live = new MarketLive();

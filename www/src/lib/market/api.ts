import type { Auction, Listing, PaginatedResponse, Response } from '../types';
import { get, getPaginated, post } from '../request';

const BASE = '/apis/market';

export type AuctionSort = 'ending_soon' | 'newest' | 'price_low' | 'price_high' | 'bids';

/** What the auctions page can narrow down to. A null price is no limit. */
export type AuctionFilters = {
	minPrice: number | null;
	maxPrice: number | null;
	sort: AuctionSort;
};

export type ListingSearch = { query: string };
export type AuctionSearch = ListingSearch & AuctionFilters;

// The latest sales show their error in place of the cards, not as a toast.
const quiet = { notifyOnError: false };

export const getLatestListings = (): Promise<Response<Listing[]>> =>
	get<Listing[]>(`${BASE}/latest/listings`, quiet);

export const getLatestAuctions = (): Promise<Response<Auction[]>> =>
	get<Auction[]>(`${BASE}/latest/auctions`, quiet);

export function getListings(
	search: ListingSearch,
	page: number
): Promise<PaginatedResponse<Listing>> {
	const params = new URLSearchParams({ query: search.query, p: String(page) });
	return getPaginated<Listing>(`${BASE}/listings?${params}`);
}

export function getAuctions(
	search: AuctionSearch,
	page: number
): Promise<PaginatedResponse<Auction>> {
	const params = new URLSearchParams({ query: search.query, p: String(page), sort: search.sort });
	if (search.minPrice !== null) params.set('min_price', String(search.minPrice));
	if (search.maxPrice !== null) params.set('max_price', String(search.maxPrice));
	return getPaginated<Auction>(`${BASE}/auctions?${params}`);
}

/** Buys a listing. Signed out, the answer redirects to the login. */
export const purchaseListing = (id: string): Promise<Response<boolean>> =>
	post<boolean>(`${BASE}/listings/${id}`);

/** Bids on an auction. Signed out, the answer redirects to the login. */
export const bidOnAuction = (id: string, amount: number): Promise<Response<boolean>> =>
	post<boolean>(`${BASE}/auctions/${id}`, { bid_amount: amount });

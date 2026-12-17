import { describe, expect, it } from 'vitest';
import { filterCards } from './filter';
import type { OwnedCard } from '../activity/api';

const card = (name: string, grimm: boolean, favorite: boolean) =>
	({ id: name, name, grimm, favorite }) as OwnedCard;
const cards = [
	card('Ruby Rose', false, true),
	card('Beowolf', true, false),
	card('Weiss', false, false)
];
const none = { name: '', kind: 'all' as const, favorites: false };

describe('filterCards', () => {
	it('keeps everything without filters, in order', () => {
		expect(filterCards(cards, none).map((c) => c.id)).toEqual(['Ruby Rose', 'Beowolf', 'Weiss']);
	});

	it('matches a name substring, case and spaces ignored', () => {
		expect(filterCards(cards, { ...none, name: ' rUBY ' }).map((c) => c.id)).toEqual(['Ruby Rose']);
	});

	it('splits characters and Grimm', () => {
		expect(filterCards(cards, { ...none, kind: 'grimm' }).map((c) => c.id)).toEqual(['Beowolf']);
		expect(filterCards(cards, { ...none, kind: 'characters' }).map((c) => c.id)).toEqual([
			'Ruby Rose',
			'Weiss'
		]);
	});

	it('keeps favourites only', () => {
		expect(filterCards(cards, { ...none, favorites: true }).map((c) => c.id)).toEqual([
			'Ruby Rose'
		]);
	});
});

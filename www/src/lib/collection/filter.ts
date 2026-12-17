// The collection's filters, as /inventory has them: a name substring, the
// kind of card and favourites only.
import type { OwnedCard } from '../activity/api';

export type Kind = 'all' | 'characters' | 'grimm';

export type CardFilters = { name: string; kind: Kind; favorites: boolean };

/** The cards passing the filters, in backpack order. */
export function filterCards(cards: OwnedCard[], f: CardFilters): OwnedCard[] {
	const name = f.name.trim().toLowerCase();
	return cards.filter(
		(c) =>
			(!name || c.name.toLowerCase().includes(name)) &&
			(f.kind === 'all' || (f.kind === 'grimm') === c.grimm) &&
			(!f.favorites || c.favorite)
	);
}

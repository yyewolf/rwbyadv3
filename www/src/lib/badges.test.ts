import { describe, expect, it } from 'vitest';
import { newBadgeLine } from './badges';

describe('newBadgeLine', () => {
	it('shows the medal, the emoji and the name', () => {
		expect(newBadgeLine({ id: 'team-rwby', name: 'RWBY Fan', emoji: '🌹' })).toBe(
			'🏅 New badge: 🌹 RWBY Fan'
		);
	});
});

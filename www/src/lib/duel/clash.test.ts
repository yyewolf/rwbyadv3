import { describe, expect, it } from 'vitest';
import { beaten, clashName } from './clash';

describe('clash', () => {
	it('is a cycle over the three types', () => {
		expect(beaten('dash')).toBe('ranged');
		expect(beaten('ranged')).toBe('melee');
		expect(beaten('melee')).toBe('dash');
	});

	it('leaves neutral moves out', () => {
		expect(beaten('none')).toBeUndefined();
		expect(beaten('')).toBeUndefined();
		expect(clashName('none')).toBe('');
	});
});

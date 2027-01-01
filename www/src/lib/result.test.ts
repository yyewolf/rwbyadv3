import { describe, expect, it } from 'vitest';
import { settle } from './result';
import type { Response } from './types';

const answer = (body: unknown) => Promise.resolve(body as Response<unknown>);

describe('settle', () => {
	it('unwraps the envelope', async () => {
		const res = await settle(answer({ meta: { success: true }, data: [1] }));
		expect(res).toEqual({ ok: true, data: [1] });
	});

	it('takes a plain body as the data', async () => {
		const res = await settle(answer({ id: 'a' }));
		expect(res).toEqual({ ok: true, data: { id: 'a' } });
	});

	it("tells the server's sentence", async () => {
		const res = await settle(
			answer({ meta: { success: false }, data: null, error: { message: 'Too late.' } })
		);
		expect(res).toEqual({ ok: false, error: 'Too late.' });
	});

	it('has a sentence of its own when the server gives none', async () => {
		const error = 'Something went wrong. Try again.';
		expect(await settle(answer({ meta: { success: false } }))).toEqual({ ok: false, error });
		expect(await settle(answer({ meta: { success: true }, data: null }))).toEqual({
			ok: false,
			error
		});
	});
});

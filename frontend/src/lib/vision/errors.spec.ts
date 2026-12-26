import { describe, expect, it } from 'vitest';
import { ApiError } from '#lib/api/client.js';
import { errorText } from '#lib/errors.js';
import { m } from '#lib/paraglide/messages.js';
import { visionErrorText } from './errors';

describe('visionErrorText', () => {
	it('explains refusals that only happen here, and leaves the rest to the shared text', () => {
		const refused = (code: string) => new ApiError('http', 409, code);
		expect(visionErrorText(refused('reward_locked'))).toBe(m.wish_error_locked());
		expect(visionErrorText(refused('area_archived'))).toBe(errorText(refused('area_archived')));
		expect(visionErrorText(new Error('x'))).toBe(m.error_unknown());
	});
});

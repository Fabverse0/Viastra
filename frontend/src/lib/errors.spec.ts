import { expect, it } from 'vitest';
import { ApiError } from '#lib/api/client.js';
import { errorText } from './errors';
import { m } from './paraglide/messages.js';

it.each([
	['a known refusal', new ApiError('http', 422, 'invalid_title'), m.error_title],
	['a day that is over', new ApiError('http', 422, 'invalid_focus_date'), m.error_focus_date],
	['an unknown refusal', new ApiError('http', 422, 'invalid_status'), m.error_refused],
	['a refusal without a code', new ApiError('http', 400), m.error_refused],
	['a failing server', new ApiError('http', 500), m.error_unknown],
	['an ended session', new ApiError('http', 401, 'unauthenticated'), m.error_session],
	['a slow server', new ApiError('timeout'), m.error_timeout],
	['no connection', new ApiError('network'), m.error_network],
	['anything else', new Error('bug'), m.error_unknown]
])('explains %s', (_, error, message) => {
	expect(errorText(error)).toBe(message());
});

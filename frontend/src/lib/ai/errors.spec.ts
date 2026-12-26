import { expect, it } from 'vitest';
import { ApiError } from '#lib/api/client.js';
import { errorText } from '#lib/errors.js';
import { m } from '#lib/paraglide/messages.js';
import { aiErrorText } from './errors';

const refused = (code: string, status = 409) => new ApiError('http', status, code);

it('has words of its own for every refusal', () => {
	const codes = {
		already_decided: m.ai_error_decided,
		not_accepted: m.ai_error_not_accepted,
		area_archived: m.ai_error_area_archived,
		too_many_tokens: m.ai_error_too_many,
		token_inactive: m.ai_error_inactive,
		invalid_name: m.ai_error_name
	};
	for (const [code, text] of Object.entries(codes)) expect(aiErrorText(refused(code))).toBe(text());
});

it('leaves everything else to the app', () => {
	const other = refused('not_found', 404);
	expect(aiErrorText(other)).toBe(errorText(other));
	expect(aiErrorText(new Error('x'))).toBe(errorText(new Error('x')));
});

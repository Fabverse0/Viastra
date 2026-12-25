import { expect, it } from 'vitest';
import { currentState } from './current';

it.each([
	['/(app)', '/(app)', 'page'],
	['/(app)', '/(app)/log/[date]', 'true'],
	['/(app)', '/(app)/tasks', undefined],
	['/(app)/tasks', '/(app)/tasks', 'page'],
	['/(app)/tasks', '/(app)/tasks/[id]', 'true'],
	['/(app)/goals', '/(app)/goals/import', 'true'],
	['/(app)/goals', '/(app)/tasks', undefined],
	['/(app)/tasks', null, undefined]
] as const)('%s while %s is open: %s', (place, routeId, state) => {
	expect(currentState(place, routeId)).toBe(state);
});

import { expect, it } from 'vitest';
import { skyPeriod } from './sky';

it.each([
	[0, 'night'],
	[2, 'night'],
	[3, 'morning'],
	[10, 'morning'],
	[11, 'day'],
	[17, 'day'],
	[18, 'night'],
	[23, 'night']
])('at %i the sky is %s', (hour, period) => {
	expect(skyPeriod(hour)).toBe(period);
});

import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { areaIcons, areaTones } from './look';

const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8');

/** The values the backend accepts, read from the switch that checks them. */
function accepted(field: 'color' | 'icon'): string[] {
	const source = read('../../../../backend/internal/areas/input.go');
	const cases = new RegExp(`switch ${field} \\{\\s*case ([^:]+):`).exec(source)?.[1] ?? '';
	return [...cases.matchAll(/"([^"]+)"/g)].map(([, value]) => value).sort();
}

describe('the look of an area', () => {
	it('has a tone for every colour of the backend, and no other', () => {
		expect(accepted('color')).toHaveLength(9);
		expect(Object.keys(areaTones).sort()).toEqual(accepted('color'));
	});

	it('has an icon for every icon of the backend, and no other', () => {
		expect(accepted('icon')).toHaveLength(8);
		expect(Object.keys(areaIcons).sort()).toEqual(accepted('icon'));
		expect(Object.values(areaIcons).every(Boolean)).toBe(true);
	});

	it('only uses tokens that exist', () => {
		const css = read('../../routes/layout.css');
		for (const { strong, soft } of Object.values(areaTones)) {
			for (const value of [strong, soft]) {
				expect(css).toContain(`${value.slice('var('.length, -1)}: #`);
			}
		}
	});
});

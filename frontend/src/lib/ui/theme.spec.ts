import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { GROUND, isDark, parseTheme, THEME_KEY } from './theme';

describe('parseTheme', () => {
	it('keeps a known choice', () => {
		expect(parseTheme('dark')).toBe('dark');
		expect(parseTheme('light')).toBe('light');
	});
	it('follows the device without a choice or with an unknown one', () => {
		expect(parseTheme(null)).toBe('system');
		expect(parseTheme('sepia')).toBe('system');
	});
});

describe('isDark', () => {
	it('only asks the device when the user follows it', () => {
		expect(isDark('system', true)).toBe(true);
		expect(isDark('system', false)).toBe(false);
		expect(isDark('light', true)).toBe(false);
		expect(isDark('dark', false)).toBe(true);
	});
});

describe('app.html', () => {
	// The script there runs before the app and cannot import anything.
	const html = readFileSync('src/app.html', 'utf8');
	it('uses the same key and colours', () => {
		expect(html).toContain(`'${THEME_KEY}'`);
		expect(html).toContain(GROUND.light);
		expect(html).toContain(GROUND.dark);
	});
});

describe('layout.css', () => {
	const css = readFileSync('src/routes/layout.css', 'utf8');
	it('has the colours of the browser bar as the ground of both themes', () => {
		expect(css).toContain(`--color-ground: ${GROUND.light};`);
		expect(css).toContain(`--color-ground: ${GROUND.dark};`);
	});
});

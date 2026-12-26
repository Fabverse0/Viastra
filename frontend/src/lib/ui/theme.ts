/** Kept on the device, because a phone and a laptop are used in different light. */
export const THEME_KEY = 'viastra:theme';
export const themes = ['system', 'light', 'dark'] as const;
export type Theme = (typeof themes)[number];

/** The ground of both themes, for the bar of the browser. The same as in layout.css and app.html. */
export const GROUND = { light: '#efefed', dark: '#171716' };

export function parseTheme(stored: string | null): Theme {
	return themes.find((theme) => theme === stored) ?? 'system';
}

export function isDark(theme: Theme, deviceIsDark: boolean): boolean {
	return theme === 'dark' || (theme === 'system' && deviceIsDark);
}

const device = () => matchMedia('(prefers-color-scheme: dark)');

export function currentTheme(): Theme {
	try {
		return parseTheme(localStorage.getItem(THEME_KEY));
	} catch {
		return 'system'; // Storage can be blocked.
	}
}

export function applyTheme(theme = currentTheme()) {
	const name = isDark(theme, device().matches) ? 'dark' : 'light';
	document.documentElement.dataset.theme = name;
	document.querySelector('meta[name="theme-color"]')?.setAttribute('content', GROUND[name]);
}

export function chooseTheme(theme: Theme) {
	try {
		if (theme === 'system') localStorage.removeItem(THEME_KEY);
		else localStorage.setItem(THEME_KEY, theme);
	} catch {
		// Without storage the choice lasts until the page is closed.
	}
	applyTheme(theme);
}

/** Follows the device, and a choice that was made in another tab. */
export function watchTheme() {
	device().addEventListener('change', () => applyTheme());
	addEventListener('storage', ({ key }) => {
		if (key === THEME_KEY || key === null) applyTheme();
	});
}

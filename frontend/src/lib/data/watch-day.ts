import { currentDay } from '#lib/dates.js';

type Page = Pick<Document, 'visibilityState' | 'addEventListener' | 'removeEventListener'>;

/**
 * Calls refresh when the day on screen is over while the page is visible, or when the page becomes
 * visible after that. Repeats it until `shown` is the new day. Returns a function that stops it.
 */
export function watchDay(
	timeZone: string,
	shown: () => string | undefined,
	refresh: () => void,
	page: Page = document
): () => void {
	function check() {
		const day = shown();
		if (page.visibilityState !== 'visible' || day === undefined) return;
		if (day !== currentDay(timeZone)) refresh();
	}
	const timer = setInterval(check, 60_000);
	page.addEventListener('visibilitychange', check);
	return () => {
		clearInterval(timer);
		page.removeEventListener('visibilitychange', check);
	};
}

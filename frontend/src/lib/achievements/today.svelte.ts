import { watchDay } from '#lib/data/watch-day.js';
import { currentDay } from '#lib/dates.js';

/** The day of the user, also after it changes at 03.00. Call it while a component starts. */
export function useToday(timeZone: () => string): { readonly date: string } {
	let changes = $state(0);
	const date = $derived.by(() => {
		void changes;
		return currentDay(timeZone());
	});
	$effect(() =>
		watchDay(
			timeZone(),
			() => date,
			() => changes++
		)
	);
	return {
		get date() {
			return date;
		}
	};
}

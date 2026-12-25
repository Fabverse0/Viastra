import { createSubscriber } from 'svelte/reactivity';

const subscribe = createSubscriber((update) => {
	const timer = setInterval(update, 30_000);
	// Timers stand still in a page that is not visible.
	document.addEventListener('visibilitychange', update);
	return () => {
		clearInterval(timer);
		document.removeEventListener('visibilitychange', update);
	};
});

/** The time now. What reads it on screen follows the clock. */
export function now(): Date {
	subscribe();
	return new Date();
}

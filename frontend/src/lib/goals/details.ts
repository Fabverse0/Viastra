/** Closes a <details>. Focus inside it goes to its summary, because a hidden control loses it. */
export function closeDetails(details: HTMLDetailsElement | undefined) {
	if (!details) return;
	if (details.contains(document.activeElement)) details.querySelector('summary')?.focus();
	details.open = false;
}

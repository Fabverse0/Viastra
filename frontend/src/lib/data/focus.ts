import { tick } from 'svelte';

/**
 * A control loses focus when it is disabled, and when it disappears or its row moves to another
 * list. Keyboard and screen reader users would then start at the top of the page again. Call this
 * before the change and the result after it. `next` names what comes after the control, if the
 * heading of its section is too far back.
 */
export function rememberFocus(next?: () => HTMLElement | null | undefined): () => Promise<void> {
	if (typeof document === 'undefined') return () => Promise.resolve();
	const control = document.activeElement;
	const heading = control?.closest('section')?.querySelector<HTMLElement>('h2');
	const isLost = () => document.activeElement === document.body;
	return async () => {
		await tick();
		if (!(control instanceof HTMLElement) || !isLost()) return;
		if (control !== document.body) control.focus({ preventScroll: true });
		if (isLost()) next?.()?.focus();
		if (!isLost()) return;
		const target = heading?.isConnected ? heading : document.getElementById('content');
		target?.setAttribute('tabindex', '-1');
		target?.focus({ preventScroll: true });
	};
}

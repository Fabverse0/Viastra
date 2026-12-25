/**
 * For an element with tabindex="-1" around something that can be tried again. The button for that
 * is removed once loading works, and the keyboard would then start at the top of the page.
 */
export function focusAfterRetry(resource: { error: unknown }) {
	return (node: HTMLElement) => {
		let failed = false;
		$effect(() => {
			if (resource.error !== undefined) failed = true;
			else if (failed) {
				failed = false;
				if (document.activeElement === document.body) node.focus({ preventScroll: true });
			}
		});
	};
}

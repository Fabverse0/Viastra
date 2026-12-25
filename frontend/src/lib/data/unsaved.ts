import { onDestroy } from 'svelte';
import { beforeNavigate, type BeforeNavigate } from '$app/navigation';
import { m } from '#lib/paraglide/messages.js';

const guards = new Set<() => boolean>();

/** The last answer. Every form on a page is told about the same navigation. */
let asked: { navigation: BeforeNavigate; leave: boolean } | undefined;
/** Someone already agreed to lose what is not saved. */
let agreed = false;

/**
 * Asks before leaving a page with text that is not saved. Call it while a component starts. Text
 * that is `keptInApp`, because it lives in the menu, is only lost when the app itself is left.
 */
export function guardUnsaved(hasChanges: () => boolean, { keptInApp = false } = {}) {
	guards.add(hasChanges);
	onDestroy(() => guards.delete(hasChanges));
	beforeNavigate((navigation) => {
		if (agreed || !hasChanges()) return;
		const { from, to, willUnload } = navigation;
		// The browser asks by itself when the whole page goes away.
		if (willUnload) return navigation.cancel();
		// A change of the query, such as a filter, keeps the page and its forms.
		if (to?.url.pathname === from?.url.pathname) return;
		if (keptInApp && to?.route.id?.startsWith('/(app)')) return;
		if (asked?.navigation !== navigation) {
			asked = { navigation, leave: confirm(m.unsaved_confirm()) };
		}
		if (!asked.leave) navigation.cancel();
	});
}

/**
 * For work that ends in leaving and cannot be taken back, such as signing out. Asks first, and
 * not again for a navigation inside the work. Resolves to false when someone wants to stay.
 */
export async function leaveUnsaved(question: string, work: () => unknown): Promise<boolean> {
	if ([...guards].some((hasChanges) => hasChanges()) && !confirm(question)) return false;
	agreed = true;
	try {
		await work();
		return true;
	} finally {
		agreed = false;
	}
}

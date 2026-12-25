import { beforeNavigate, type BeforeNavigate } from '$app/navigation';
import { m } from '#lib/paraglide/messages.js';

/** The last answer. Every form on a page is told about the same navigation. */
let asked: { navigation: BeforeNavigate; leave: boolean } | undefined;

/** Asks before leaving a page with text that is not saved. Call it while a component starts. */
export function guardUnsaved(hasChanges: () => boolean) {
	beforeNavigate((navigation) => {
		if (!hasChanges()) return;
		const { from, to, willUnload } = navigation;
		// The browser asks by itself when the whole page goes away.
		if (willUnload) return navigation.cancel();
		// A change of the query, such as a filter, keeps the page and its forms.
		if (to?.url.pathname === from?.url.pathname) return;
		if (asked?.navigation !== navigation) {
			asked = { navigation, leave: confirm(m.unsaved_confirm()) };
		}
		if (!asked.leave) navigation.cancel();
	});
}

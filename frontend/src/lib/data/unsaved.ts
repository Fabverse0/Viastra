import { beforeNavigate } from '$app/navigation';
import { m } from '#lib/paraglide/messages.js';

/** Asks before leaving a page with text that is not saved. Call it while a component starts. */
export function guardUnsaved(hasChanges: () => boolean) {
	beforeNavigate((navigation) => {
		if (!hasChanges()) return;
		// The browser asks by itself when the whole page goes away.
		if (navigation.willUnload || !confirm(m.unsaved_confirm())) navigation.cancel();
	});
}

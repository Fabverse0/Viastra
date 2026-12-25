import { goto } from '$app/navigation';
import { resolve } from '$app/paths';
import { getPageOwner, setPageOwner } from '#lib/api/client.js';
import { signOut } from '#lib/api/auth.js';
import { m } from '#lib/paraglide/messages.js';
import { clearPush } from '#lib/push.js';
import { forgetDrafts } from './kept-drafts';
import { noteSignedOut, session } from './session.svelte';
import { clearPersonal } from './personal';
import { leaveUnsaved } from './unsaved';

/**
 * Signs out, leaves nothing personal in this browser and opens the login page. Asks first when
 * text would be lost, and resolves to false when someone wants to stay. Rejects when the session
 * may still be active.
 */
export function leaveAccount(options: { everywhere?: boolean } = {}): Promise<boolean> {
	return leaveUnsaved(m.shell_sign_out_confirm(), async () => {
		const owner = getPageOwner();
		try {
			await signOut(options);
		} catch (error) {
			noteSignedOut(error);
			throw error;
		}
		session.ended = true;
		if (owner) forgetDrafts(owner);
		clearPersonal();
		await clearPush(owner);
		await goto(resolve('/login'), { invalidateAll: true });
		setPageOwner(undefined);
	});
}

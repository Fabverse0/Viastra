import { goto } from '$app/navigation';
import { resolve } from '$app/paths';
import { signOut } from '#lib/api/auth.js';
import { m } from '#lib/paraglide/messages.js';
import { clearPush } from '#lib/push.js';
import { clearPersonal } from './personal';
import { leaveUnsaved } from './unsaved';

/**
 * Signs out, leaves nothing personal in this browser and opens the login page. Asks first when
 * text would be lost, and resolves to false when someone wants to stay. Rejects when the session
 * may still be active.
 */
export function leaveAccount(options: { everywhere?: boolean } = {}): Promise<boolean> {
	return leaveUnsaved(m.shell_sign_out_confirm(), async () => {
		await signOut(options);
		clearPersonal();
		await clearPush();
		await goto(resolve('/login'), { invalidateAll: true });
	});
}

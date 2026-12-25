import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import { getCurrentUser } from '#lib/api/auth.js';
import { adoptAccountLocale } from '#lib/settings/language.js';
import type { LayoutLoad } from './$types';

// Only decides what to show. The backend checks the session on every request.
export const load: LayoutLoad = async ({ fetch }) => {
	const user = await getCurrentUser(fetch);
	if (!user) redirect(307, resolve('/login'));
	// Before anything is drawn, so that the page needs no reload.
	adoptAccountLocale(user.locale);
	return { user };
};

import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import { getCurrentUser } from '#lib/api/auth.js';
import type { LayoutLoad } from './$types';

// Only decides what to show. The backend checks the session on every request.
export const load: LayoutLoad = async ({ fetch }) => {
	const user = await getCurrentUser(fetch);
	if (!user) redirect(307, resolve('/login'));
	return { user };
};

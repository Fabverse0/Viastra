import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import { getCurrentUser } from '#lib/api/auth.js';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch }) => {
	if (await getCurrentUser(fetch)) redirect(307, resolve('/(app)'));
};

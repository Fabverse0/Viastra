import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import { getTodayLog } from '#lib/api/dailylog.js';
import type { PageLoad } from './$types';

// The date stays in the address, so a log that is open at 03:00 does not move to the next day
// while someone is writing in it.
export const load: PageLoad = async ({ fetch }) => {
	const { date } = await getTodayLog({ fetchFn: fetch });
	redirect(307, resolve('/(app)/log/[date]', { date }));
};

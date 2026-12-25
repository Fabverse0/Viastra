import { pathSegment, request, type ApiOptions } from './client';

export type Mood = 1 | 2 | 3 | 4 | 5;
export type PatchDailyLogInput = {
	mood?: Mood | null;
	moodTags?: string[];
	note?: string;
	gratitude?: string;
};

export type DailyLog = Required<PatchDailyLogInput> & {
	/** Null while nothing is stored for the day. */
	id: string | null;
	date: string;
	updatedAt: string | null;
};
export type DailyLogList = { dailyLogs: DailyLog[] };
export type DailyLogRange = { from: string; to: string };

export function listDailyLogs(query: DailyLogRange, options?: ApiOptions) {
	return request<DailyLogList>('/daily-logs', { ...options, query });
}

export function getTodayLog(options?: ApiOptions) {
	return request<DailyLog>('/daily-logs/today', options);
}

export async function getDailyLog(date: string, options?: ApiOptions) {
	return request<DailyLog>(`/daily-logs/${pathSegment(date)}`, options);
}

export async function patchDailyLog(
	date: string,
	body: PatchDailyLogInput & { expectedUpdatedAt?: string | null },
	options?: ApiOptions
) {
	return request<DailyLog>(`/daily-logs/${pathSegment(date)}`, {
		...options,
		method: 'PATCH',
		body
	});
}

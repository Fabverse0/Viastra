import { request } from './client';

export type Health = 'ok' | 'degraded' | 'unreachable';

const TIMEOUT_MS = 5000;

/** Never rejects: every failure to get a valid answer means "unreachable". */
export async function checkHealth(fetchFn: typeof fetch = fetch): Promise<Health> {
	try {
		// The backend answers 503 with a JSON body when only the database is down.
		const body = await request<unknown>('/health', {
			fetchFn,
			timeoutMs: TIMEOUT_MS,
			acceptHttpErrors: true
		});
		const status = typeof body === 'object' && body && 'status' in body ? body.status : undefined;
		return status === 'ok' || status === 'degraded' ? status : 'unreachable';
	} catch {
		return 'unreachable';
	}
}

import { PUBLIC_API_BASE_URL } from '$app/env/public';

export type Health = 'ok' | 'degraded' | 'unreachable';

const TIMEOUT_MS = 5000;

/** Never rejects: every failure to get a valid answer means "unreachable". */
export async function checkHealth(fetchFn: typeof fetch = fetch): Promise<Health> {
	try {
		const response = await fetchFn(`${PUBLIC_API_BASE_URL}/health`, {
			signal: AbortSignal.timeout(TIMEOUT_MS)
		});
		// The backend answers 503 with a JSON body when only the database is down.
		const body: unknown = await response.json();
		const status = typeof body === 'object' && body && 'status' in body ? body.status : undefined;
		return status === 'ok' || status === 'degraded' ? status : 'unreachable';
	} catch {
		return 'unreachable';
	}
}

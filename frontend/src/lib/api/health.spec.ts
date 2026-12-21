import { describe, expect, it, vi } from 'vitest';
import { checkHealth } from './health';

const respond = (body: string, status: number) => () =>
	Promise.resolve(new Response(body, { status }));

describe('checkHealth', () => {
	it('reports ok', async () => {
		const result = await checkHealth(respond('{"status":"ok","database":"ok"}', 200));
		expect(result).toBe('ok');
	});

	it('uses a five-second timeout', async () => {
		const timeoutFn = vi.spyOn(AbortSignal, 'timeout');
		try {
			await expect(checkHealth(respond('{"status":"ok"}', 200))).resolves.toBe('ok');
			expect(timeoutFn).toHaveBeenCalledWith(5_000);
		} finally {
			timeoutFn.mockRestore();
		}
	});

	it('reports degraded when the backend answers 503', async () => {
		const body = '{"status":"degraded","database":"unavailable"}';
		expect(await checkHealth(respond(body, 503))).toBe('degraded');
	});

	it.each(['<h1>Bad gateway</h1>', 'null', '{"status":"other"}'])(
		'reports unreachable for the unexpected body %s',
		async (body) => {
			expect(await checkHealth(respond(body, 502))).toBe('unreachable');
		}
	);

	it('reports unreachable when the request fails', async () => {
		const result = await checkHealth(() => Promise.reject(new TypeError('network error')));
		expect(result).toBe('unreachable');
	});
});

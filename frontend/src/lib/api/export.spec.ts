import { expect, it, vi } from 'vitest';
import { ApiError } from './client';
import { exportData } from './export';

const zip = new Uint8Array([0x50, 0x4b, 0x05, 0x06, 0xff]);
const headers = {
	'Content-Type': 'application/zip',
	'Content-Disposition': 'attachment; filename="viastra-export-2026-12-23.zip"'
};
const respond = (body: BodyInit | null, init: ResponseInit) =>
	vi.fn<typeof fetch>(() => Promise.resolve(new Response(body, init)));

it('returns the bytes and the file name, with time for a large archive', async () => {
	const timeoutFn = vi.spyOn(AbortSignal, 'timeout');
	try {
		const fetchFn = respond(zip, { headers });
		const { blob, fileName } = await exportData({ fetchFn });
		expect(new Uint8Array(await blob.arrayBuffer())).toEqual(zip);
		expect(fileName).toBe('viastra-export-2026-12-23.zip');
		expect(fetchFn).toHaveBeenCalledWith('/api/export', expect.objectContaining({ method: 'GET' }));
		expect(timeoutFn).toHaveBeenCalledWith(600_000);
	} finally {
		timeoutFn.mockRestore();
	}
});

it.each([undefined, 'attachment', 'attachment; filename="../evil.zip"'])(
	'falls back to a fixed file name for %s',
	async (disposition) => {
		const init = { headers: { 'Content-Type': 'application/zip' } as Record<string, string> };
		if (disposition) init.headers['Content-Disposition'] = disposition;
		const { fileName } = await exportData({ fetchFn: respond(zip, init) });
		expect(fileName).toBe('viastra-export.zip');
	}
);

it.each([
	{ status: 409, code: 'export_in_progress' },
	{ status: 500, code: 'internal' },
	{ status: 401, code: 'unauthenticated' }
])('rejects a $status response with its code', async ({ status, code }) => {
	const fetchFn = vi.fn<typeof fetch>(() =>
		Promise.resolve(Response.json({ error: code }, { status }))
	);
	const result = exportData({ fetchFn });
	await expect(result).rejects.toBeInstanceOf(ApiError);
	await expect(result).rejects.toMatchObject({ kind: 'http', status, code });
});

it('rejects a successful response that is not an archive', async () => {
	const fetchFn = respond('<h1>Sign in</h1>', { headers: { 'Content-Type': 'text/html' } });
	await expect(exportData({ fetchFn })).rejects.toMatchObject({
		kind: 'invalid_response',
		status: 200
	});
});

it('rejects a download that breaks off', async () => {
	const body = new ReadableStream({
		start(controller) {
			controller.enqueue(zip);
			controller.error(new TypeError('connection closed'));
		}
	});
	await expect(exportData({ fetchFn: respond(body, { headers }) })).rejects.toMatchObject({
		kind: 'network',
		status: 200
	});
});

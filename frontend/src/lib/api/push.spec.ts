import { expect, it, vi } from 'vitest';
import {
	getPushStatus,
	registerPushDevice,
	removePushDevice,
	sendTestPush,
	type PushDevice
} from './push';

const device: PushDevice = {
	id: '019b0000-0000-7000-8000-000000000001',
	browser: 'chrome',
	platform: 'windows',
	current: true,
	status: 'active',
	createdAt: '2027-01-05T00:00:00Z'
};

it('gets the push status', async () => {
	const status = { available: true, publicKey: 'BKey', devices: [device] };
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(status));
	await expect(getPushStatus({ fetchFn })).resolves.toEqual(status);
	expect(fetchFn).toHaveBeenCalledWith('/api/push', expect.objectContaining({ method: 'GET' }));
});

it('registers a device', async () => {
	const body = { endpoint: 'https://fcm.googleapis.com/x', keys: { p256dh: 'B', auth: 'a' } };
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(device, { status: 201 }));
	await expect(registerPushDevice(body, { fetchFn })).resolves.toEqual(device);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/push/devices',
		expect.objectContaining({ method: 'POST', body: JSON.stringify(body) })
	);
});

it('removes a device', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }));
	await expect(removePushDevice(device.id, { fetchFn })).resolves.toBeUndefined();
	expect(fetchFn).toHaveBeenCalledWith(
		`/api/push/devices/${device.id}/remove`,
		expect.objectContaining({ method: 'POST' })
	);
});

it('sends a test notification', async () => {
	const answer = { results: [{ deviceId: device.id, status: 'sent' }] };
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(answer));
	await expect(sendTestPush({ fetchFn })).resolves.toEqual(answer);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/push/test',
		expect.objectContaining({ method: 'POST' })
	);
});

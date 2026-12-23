import { expect, it, vi } from 'vitest';
import { clientId } from './client';
import {
	getNotificationSettings,
	patchNotificationSettings,
	type NotificationSettings
} from './notifications';

const settings: NotificationSettings = {
	quietHours: { start: '22:00', end: '06:00' },
	checkInTime: '21:00',
	morningSummaryTime: '06:30',
	telegramEnabled: false,
	webPushEnabled: false
};

it('gets the notification settings', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(settings));
	await expect(getNotificationSettings({ fetchFn })).resolves.toEqual(settings);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/settings/notifications',
		expect.objectContaining({ method: 'GET' })
	);
});

it('patches only the fields supplied, including explicit nulls', async () => {
	const saved = { ...settings, quietHours: null, morningSummaryTime: null };
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(saved));
	const patch = { quietHours: null, morningSummaryTime: null };
	await expect(patchNotificationSettings(patch, { fetchFn })).resolves.toEqual(saved);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/settings/notifications',
		expect.objectContaining({
			method: 'PATCH',
			headers: { 'Content-Type': 'application/json', 'X-Client-Id': clientId },
			body: JSON.stringify(patch)
		})
	);
});

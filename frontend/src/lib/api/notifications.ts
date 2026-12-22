import { request, type ApiOptions } from './client';

/** Times are "HH:MM" in the user's time zone. */
export type QuietHours = { start: string; end: string };

export type NotificationSettings = {
	/** Null when off. The period crosses midnight when end is before start. */
	quietHours: QuietHours | null;
	checkInTime: string;
	/** Null when the summary is off. */
	morningSummaryTime: string | null;
	telegramEnabled: boolean;
	webPushEnabled: boolean;
};

export type PatchNotificationSettingsInput = Partial<NotificationSettings>;

export function getNotificationSettings(options?: ApiOptions) {
	return request<NotificationSettings>('/settings/notifications', options);
}

export function patchNotificationSettings(
	body: PatchNotificationSettingsInput,
	options?: ApiOptions
) {
	return request<NotificationSettings>('/settings/notifications', {
		...options,
		method: 'PATCH',
		body
	});
}

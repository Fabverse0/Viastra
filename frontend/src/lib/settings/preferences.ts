import type { CreateAreaInput, PatchAreaInput } from '#lib/api/areas.js';
import type {
	NotificationSettings,
	PatchNotificationSettingsInput,
	QuietHours
} from '#lib/api/notifications.js';

export function moveArea(ids: readonly string[], id: string, to: number) {
	const from = ids.indexOf(id);
	if (from < 0 || to < 0 || to >= ids.length || to === from) return;
	const next = [...ids];
	next.splice(from, 1);
	next.splice(to, 0, id);
	return next;
}

export function areaPatch(area: CreateAreaInput, form: CreateAreaInput): PatchAreaInput {
	const name = form.name.trim();
	return {
		...(name !== area.name && { name }),
		...(form.icon !== area.icon && { icon: form.icon }),
		...(form.color !== area.color && { color: form.color })
	};
}

/**
 * The device's zone first, then the saved one. Either may be an alias that Intl does not list.
 * Names without a region, and posix/ or right/, depend on the server and are refused by it.
 */
export function timeZones(
	device: string,
	stored: string,
	supported = Intl.supportedValuesOf('timeZone')
) {
	return [...new Set([device, stored, ...supported, 'UTC'])].filter(
		(zone) => /^([A-Za-z]+\/|UTC$)/.test(zone) && !/^(posix|right)\//.test(zone)
	);
}

export function searchZones(zones: readonly string[], query: string) {
	const plain = (text: string) => text.trim().toLowerCase().replaceAll('_', ' ');
	const wanted = plain(query);
	return wanted ? zones.filter((zone) => plain(zone).includes(wanted)) : [];
}

export function schedule(settings: NotificationSettings) {
	return {
		quiet: !!settings.quietHours,
		start: settings.quietHours?.start ?? '22:00',
		end: settings.quietHours?.end ?? '06:00',
		checkInTime: settings.checkInTime,
		morning: !!settings.morningSummaryTime,
		summary: settings.morningSummaryTime ?? '06:30'
	};
}

export function schedulePatch(
	stored: NotificationSettings,
	form: ReturnType<typeof schedule>
): PatchNotificationSettingsInput {
	const quietHours = form.quiet ? { start: form.start, end: form.end } : null;
	const morningSummaryTime = form.morning ? form.summary : null;
	const patch: PatchNotificationSettingsInput = {};
	if (stored.quietHours?.start !== quietHours?.start || stored.quietHours?.end !== quietHours?.end)
		patch.quietHours = quietHours;
	if (stored.checkInTime !== form.checkInTime) patch.checkInTime = form.checkInTime;
	if (stored.morningSummaryTime !== morningSummaryTime)
		patch.morningSummaryTime = morningSummaryTime;
	return patch;
}

function minutes(time: string) {
	const [hour, minute] = time.split(':').map(Number);
	return hour * 60 + minute;
}

// Jobs may run half an hour apart. Neither quiet hours nor the next day can be crossed.
export function deliveryWarning(time: string, quiet: QuietHours | null) {
	if (!time) return;
	const until = (limit: string) => (minutes(limit) - minutes(time) + 1440) % 1440;
	if (quiet) {
		const { start, end } = quiet;
		if (start < end ? time >= start && time < end : time >= start || time < end) return 'quiet';
		if (until(start) < 30) return 'short';
	}
	const remaining = until('03:00');
	if (remaining > 0 && remaining < 30) return 'short';
}

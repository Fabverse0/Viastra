import type { TimelineItem } from '#lib/api/timeline.js';
import { getLocale } from '#lib/paraglide/runtime.js';

export function groupEvents(items: TimelineItem[]) {
	const days = new Map<string, TimelineItem[]>();
	const seen = new Set<string>();
	for (const item of items) {
		if (seen.has(item.id)) continue;
		seen.add(item.id);
		const events = days.get(item.day) ?? [];
		events.push(item);
		days.set(item.day, events);
	}
	return Array.from(days, ([day, events]) => ({ day, events }));
}

export function clock(moment: string, timeZone: string, locale = getLocale()) {
	return new Intl.DateTimeFormat(locale === 'en' ? 'en-GB' : 'id-ID', {
		hourCycle: 'h23',
		hour: '2-digit',
		minute: '2-digit',
		timeZone
	}).format(new Date(moment));
}

/** Events newest first, each with its time, and whether the event above already says it. */
export function withTimes(events: TimelineItem[], timeZone: string) {
	const rows = events.map((item) => ({ item, time: clock(item.occurredAt, timeZone) }));
	return rows.map((row, index) => ({ ...row, repeated: rows[index - 1]?.time === row.time }));
}

import type { TimelineItem } from '#lib/api/timeline.js';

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

export function clock(moment: string, timeZone: string) {
	return new Intl.DateTimeFormat('id-ID', {
		hourCycle: 'h23',
		hour: '2-digit',
		minute: '2-digit',
		timeZone
	})
		.format(new Date(moment))
		.replace(':', '.');
}

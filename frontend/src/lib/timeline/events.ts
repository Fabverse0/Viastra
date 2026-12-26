import type { TimelineItem } from '#lib/api/timeline.js';
import { moods } from '#lib/moods.js';
import { m } from '#lib/paraglide/messages.js';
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

export function codingTime(seconds: number) {
	const minutes = Math.floor(seconds / 60);
	const hours = Math.floor(minutes / 60);
	const rest = minutes % 60;
	if (hours === 0) return m.timeline_coding_minutes({ minutes });
	if (rest === 0) return m.timeline_coding_hours({ hours });
	return m.timeline_coding_long({ hours, minutes: rest });
}

const labels: Record<TimelineItem['type'], (item: TimelineItem) => string> = {
	'task.completed': () => m.timeline_task(),
	'note.created': () => m.timeline_note(),
	'mood.recorded': () => m.timeline_mood(),
	'goal.completed': () => m.timeline_goal(),
	'milestone.completed': () => m.timeline_milestone(),
	'achievement.created': () => m.timeline_achievement(),
	'wishlist.fulfilled': () => m.timeline_wish(),
	'commits.recorded': ({ commits = 0 }) =>
		commits === 1 ? m.timeline_commits_one() : m.timeline_commits_count({ count: commits }),
	'coding.recorded': ({ projects = [] }) =>
		projects.length > 0
			? m.timeline_coding_projects({ projects: projects.join(', ') })
			: m.timeline_coding_label()
};

/** What an event says: a small line about its kind, and the thing itself. */
export function describe(item: TimelineItem) {
	return {
		label: labels[item.type](item),
		text: item.mood
			? moods[item.mood - 1].label()
			: item.seconds !== undefined
				? codingTime(item.seconds)
				: item.title
	};
}

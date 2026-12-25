import type { DailyLog, Mood, PatchDailyLogInput } from '#lib/api/dailylog.js';
import { parseTags } from '#lib/tags.js';

export type LogForm = { mood: Mood | null; tags: string; note: string; gratitude: string };

const joinTags = (tags: string[]) => tags.join(', ');

export function logForm({ mood, moodTags, note, gratitude }: DailyLog): LogForm {
	return { mood, tags: joinTags(moodTags), note, gratitude };
}

/** Returns only the fields that differ, so that nothing changed elsewhere is overwritten. */
export function logChanges(log: DailyLog, form: LogForm): PatchDailyLogInput {
	const changes: PatchDailyLogInput = {};
	if (form.mood !== log.mood) changes.mood = form.mood;
	const stored = joinTags(log.moodTags);
	const tags = parseTags(form.tags);
	// The text is compared first, because a tag from elsewhere can contain a comma.
	if (form.tags !== stored && joinTags(tags) !== stored) changes.moodTags = tags;
	if (form.note !== log.note) changes.note = form.note;
	if (form.gratitude !== log.gratitude) changes.gratitude = form.gratitude;
	return changes;
}

import type {
	Achievement,
	CreateAchievementInput,
	PatchAchievementInput
} from '#lib/api/achievements.js';

export type AchievementFields = Pick<Achievement, 'title' | 'date' | 'areaId' | 'description'>;
/** The area is empty for an achievement without one. */
export type AchievementForm = Omit<AchievementFields, 'areaId'> & { areaId: string };

/** A textarea writes every line break as \n, also in text that was stored with \r\n. */
const lines = (text: string) => text.replace(/\r\n?/g, '\n');

export function blankAchievement(today: string): AchievementFields {
	return { title: '', date: today, areaId: null, description: '' };
}

export function achievementForm({ title, date, areaId, description }: AchievementFields) {
	return { title, date, areaId: areaId ?? '', description } satisfies AchievementForm;
}

/** Without a date that was not changed. The server then takes its own day, which is always right. */
export function newAchievement(
	blank: AchievementFields,
	{ title, date, areaId, description }: AchievementForm
): CreateAchievementInput {
	return {
		title: title.trim(),
		description,
		areaId: areaId || null,
		...(date !== blank.date && { date })
	};
}

/** Only the fields that differ. An automatic achievement stops following its goal in those. */
export function achievementChanges(
	stored: AchievementFields,
	form: AchievementForm
): PatchAchievementInput {
	const title = form.title.trim();
	const areaId = form.areaId || null;
	return {
		...(title !== stored.title && { title }),
		...(form.date !== stored.date && { date: form.date }),
		...(areaId !== stored.areaId && { areaId }),
		...(lines(form.description) !== lines(stored.description) && {
			description: form.description
		})
	};
}

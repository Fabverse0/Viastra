import type { Achievement } from '#lib/api/achievements.js';
import { m } from '#lib/paraglide/messages.js';
import type { AchievementView } from './filters';
import type { AchievementForm } from './form';

export const viewLabels: Record<AchievementView, () => string> = {
	all: m.achievement_view_all,
	'no-cv': m.achievement_view_no_cv,
	'no-portfolio': m.achievement_view_no_portfolio,
	'not-posted': m.achievement_view_not_posted,
	archived: m.tasks_archived
};

export const fieldLabels: Record<keyof AchievementForm, () => string> = {
	title: m.task_title,
	date: m.achievement_date,
	areaId: m.task_area,
	description: m.goal_description
};

export function sourceLabel({ source, milestoneId }: Achievement): string {
	if (source === 'manual') return m.achievement_from_hand();
	return milestoneId ? m.achievement_from_milestone() : m.achievement_from_goal();
}

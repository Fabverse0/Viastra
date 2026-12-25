import { formatDayOfYear, formatShortDay, weekdayName, weekdayOf } from '#lib/dates.js';
import { m } from '#lib/paraglide/messages.js';
import { parseRule, weekdays, type Frequency } from './recurrence';

const every: Record<Frequency, { one: () => string; more: (inputs: { count: number }) => string }> =
	{
		DAILY: { one: m.repeat_daily, more: m.repeat_daily_n },
		WEEKLY: { one: m.repeat_weekly, more: m.repeat_weekly_n },
		MONTHLY: { one: m.repeat_monthly, more: m.repeat_monthly_n },
		YEARLY: { one: m.repeat_yearly, more: m.repeat_yearly_n }
	};

const dayOfMonth = (date: string) => Number(date.slice(8));

const dayOfStart: Record<Frequency, (start: string) => string[]> = {
	DAILY: () => [],
	WEEKLY: (start) => [weekdayName(weekdayOf(start))],
	MONTHLY: (start) => [m.task_rule_day({ day: dayOfMonth(start) })],
	YEARLY: (start) => [formatDayOfYear(start)]
};

export const frequencyLabels: Record<Frequency, () => string> = {
	DAILY: m.frequency_daily,
	WEEKLY: m.frequency_weekly,
	MONTHLY: m.frequency_monthly,
	YEARLY: m.frequency_yearly
};

/**
 * For example "Setiap minggu, Senin, Kamis, sampai 1 Mar 2027". The start names the day when the
 * rule does not. It can be empty.
 */
export function describeRule(rule: string, start: string): string {
	const repeat = parseRule(rule);
	if (!repeat) return m.task_custom();
	const { one, more } = every[repeat.frequency];
	return [
		repeat.interval === 1 ? one() : more({ count: repeat.interval }),
		...(repeat.weekdays.length > 0
			? repeat.weekdays.map((day) => weekdayName(weekdays.indexOf(day)))
			: start
				? dayOfStart[repeat.frequency](start)
				: []),
		...(repeat.until ? [m.repeat_until({ date: formatShortDay(repeat.until) })] : [])
	].join(', ');
}

/** Says which months or years have no such day. A rule skips those. */
export function describeSkipped(frequency: Frequency, start: string): string | undefined {
	const day = dayOfMonth(start);
	if (frequency === 'MONTHLY' && day > 28) return m.task_skips_months({ day });
	if (frequency === 'YEARLY' && start.endsWith('-02-29')) return m.task_skips_years();
	return undefined;
}

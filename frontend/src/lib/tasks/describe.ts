import { formatShortDay, weekdayName } from '#lib/dates.js';
import { m } from '#lib/paraglide/messages.js';
import { parseRule, weekdays, type Frequency } from './recurrence';

const every: Record<Frequency, { one: () => string; more: (inputs: { count: number }) => string }> =
	{
		DAILY: { one: m.repeat_daily, more: m.repeat_daily_n },
		WEEKLY: { one: m.repeat_weekly, more: m.repeat_weekly_n },
		MONTHLY: { one: m.repeat_monthly, more: m.repeat_monthly_n },
		YEARLY: { one: m.repeat_yearly, more: m.repeat_yearly_n }
	};

export const frequencyLabels: Record<Frequency, () => string> = {
	DAILY: m.frequency_daily,
	WEEKLY: m.frequency_weekly,
	MONTHLY: m.frequency_monthly,
	YEARLY: m.frequency_yearly
};

/** For example "Setiap minggu, Senin, Kamis, sampai 1 Mar 2027". */
export function describeRule(rule: string): string {
	const repeat = parseRule(rule);
	if (!repeat) return m.task_custom();
	const { one, more } = every[repeat.frequency];
	return [
		repeat.interval === 1 ? one() : more({ count: repeat.interval }),
		...repeat.weekdays.map((day) => weekdayName(weekdays.indexOf(day))),
		...(repeat.until ? [m.repeat_until({ date: formatShortDay(repeat.until) })] : [])
	].join(', ');
}

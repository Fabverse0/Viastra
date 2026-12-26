import { DAY, clockAt, minutesInto } from './hours';

export type PlanForm = { date: string; hasHours: boolean; startTime: string; endTime: string };

export function planForm({
	date,
	start,
	end = start + 60,
	hasHours = true
}: {
	date: string;
	/** Minutes after 03:00. */
	start: number;
	end?: number;
	hasHours?: boolean;
}): PlanForm {
	return { date, hasHours, startTime: clockAt(start), endTime: clockAt(end) };
}

export function planOf({ date, hasHours, startTime, endTime }: PlanForm) {
	return hasHours ? { date, startTime, endTime } : { date };
}

/** Another start keeps the length. An input that is being typed in is empty for a moment. */
export function withPlanStart(form: PlanForm, startTime: string) {
	const { endTime } = form;
	if (!startTime || !endTime || !form.startTime) return { startTime, endTime };
	const length = minutesInto(endTime) - minutesInto(form.startTime) + DAY;
	return { startTime, endTime: clockAt(minutesInto(startTime) + length) };
}

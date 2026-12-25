export const frequencies = ['DAILY', 'WEEKLY', 'MONTHLY', 'YEARLY'] as const;
export const weekdays = ['MO', 'TU', 'WE', 'TH', 'FR', 'SA', 'SU'] as const;

export type Frequency = (typeof frequencies)[number];
export type Weekday = (typeof weekdays)[number];

/** The part of RRULE that the form offers. Days of the month and year follow from the start. */
export type Repeat = {
	frequency: Frequency;
	interval: number;
	/** Only used for WEEKLY. Empty means the weekday of the start. */
	weekdays: Weekday[];
	/** The last possible day, or an empty string. */
	until: string;
};

export function buildRule({ frequency, interval, weekdays: chosen, until }: Repeat): string {
	const parts = [`FREQ=${frequency}`];
	if (interval > 1) parts.push(`INTERVAL=${interval}`);
	if (frequency === 'WEEKLY' && chosen.length > 0) {
		parts.push(`BYDAY=${weekdays.filter((day) => chosen.includes(day)).join(',')}`);
	}
	if (until) parts.push(`UNTIL=${until.replaceAll('-', '')}`);
	return parts.join(';');
}

/** Returns null for a rule that the form cannot show without losing a part of it. */
export function parseRule(rule: string): Repeat | null {
	const parts = new Map(
		rule.split(';').map((part) => {
			const [name, value = ''] = part.split('=');
			return [name, value];
		})
	);
	const frequency = frequencies.find((name) => name === parts.get('FREQ'));
	if (!frequency) return null;
	const repeat: Repeat = { frequency, interval: 1, weekdays: [], until: '' };
	for (const [name, value] of parts) {
		if (name === 'FREQ') continue;
		if (name === 'INTERVAL' && /^[1-9]\d*$/.test(value)) {
			repeat.interval = Number(value);
		} else if (name === 'UNTIL' && /^\d{8}$/.test(value)) {
			repeat.until = `${value.slice(0, 4)}-${value.slice(4, 6)}-${value.slice(6)}`;
		} else if (name === 'BYDAY' && frequency === 'WEEKLY') {
			const days = value.split(',');
			repeat.weekdays = weekdays.filter((day) => days.includes(day));
			if (repeat.weekdays.length !== days.length) return null;
		} else {
			return null;
		}
	}
	return repeat;
}

/** A day has 24 rows on the clock, also in the two nights a year that the clock changes. */
export const DAY = 24 * 60;
const DAY_START = 3 * 60;
export const SNAP = 15;
/** A shorter block is drawn this high, so that its title stays readable. */
export const MIN_BLOCK = 30;

const pad = (value: number) => String(value).padStart(2, '0');

/** Minutes after 03:00 for a clock time, so that 01:00 comes at the end of the day. */
export function minutesInto(time: string): number {
	const [hours, minutes] = time.split(':').map(Number);
	return (hours * 60 + minutes - DAY_START + DAY) % DAY;
}

/** The other way round, as HH:MM. Also for minutes on the day before or after. */
export function clockAt(minutes: number): string {
	const clock = (((minutes + DAY_START) % DAY) + DAY) % DAY;
	return `${pad(Math.floor(clock / 60))}:${pad(clock % 60)}`;
}

export const snap = (minutes: number): number => Math.round(minutes / SNAP) * SNAP;

/** For example "14.20". */
export const showTime = (time: string): string => time.replace(':', '.');

export type Placed = { column: number; columns: number };

/** Puts blocks that overlap side by side. The result is in the order of the blocks. */
export function placeBlocks(blocks: readonly { start: number; end: number }[]): Placed[] {
	const drawnEnd = ({ start, end }: { start: number; end: number }) =>
		Math.max(end, start + MIN_BLOCK);
	const order = blocks
		.map((block, index) => ({ index, start: block.start, end: drawnEnd(block) }))
		.sort((one, other) => one.start - other.start || other.end - one.end);
	const placed: Placed[] = [];
	/** Blocks that touch each other, directly or through others, share their number of columns. */
	let group: { index: number; column: number }[] = [];
	let freeFrom: number[] = [];
	const close = () => {
		for (const { index, column } of group) placed[index] = { column, columns: freeFrom.length };
		group = [];
		freeFrom = [];
	};
	for (const { index, start, end } of order) {
		if (freeFrom.every((free) => free <= start)) close();
		const free = freeFrom.findIndex((from) => from <= start);
		const column = free < 0 ? freeFrom.length : free;
		freeFrom[column] = end;
		group.push({ index, column });
	}
	close();
	return placed;
}

export type ClockChange = {
	/** The hours that the clock leaves out or shows twice, as HH:00. */
	hours: string[];
	skipped: boolean;
};

const formats = new Map<string, Intl.DateTimeFormat>();

function wallClock(moment: number, timeZone: string): string {
	let format = formats.get(timeZone);
	if (!format) {
		format = new Intl.DateTimeFormat('sv-SE', {
			timeZone,
			dateStyle: 'short',
			timeStyle: 'short'
		});
		formats.set(timeZone, format);
	}
	return format.format(moment);
}

/** Which hours of a day the clock skips or repeats. Undefined on nearly every day. */
export function clockChange(date: string, timeZone: string): ClockChange | undefined {
	const HALF_HOUR = 30 * 60_000;
	const noon = Date.parse(`${date}T12:00:00Z`);
	// What the clock shows, read as if it were UTC. The distance to the moment is the offset.
	const offset = (moment: number) =>
		Date.parse(`${wallClock(moment, timeZone).replace(' ', 'T')}:00Z`) - moment;
	const first = noon - offset(noon);
	if (offset(first - 9 * 2 * HALF_HOUR) === offset(first + 15 * 2 * HALF_HOUR)) return undefined;

	const seen = new Map<string, number>();
	for (let moment = first - 22 * HALF_HOUR; moment < first + 34 * HALF_HOUR; moment += HALF_HOUR) {
		const shown = wallClock(moment, timeZone);
		seen.set(shown, (seen.get(shown) ?? 0) + 1);
	}
	const next = new Date(noon + DAY * 60_000).toISOString().slice(0, 10);
	const rows = Array.from({ length: 24 }, (_, row) => {
		const time = clockAt(row * 60);
		const day = row < 21 ? date : next;
		return { time, count: seen.get(`${day} ${time}`) ?? 0 };
	});
	const changed = rows.filter(({ count }) => count !== 1);
	if (changed.length === 0) return undefined;
	return { hours: changed.map(({ time }) => time), skipped: changed[0].count === 0 };
}

/** The first minute to show when the hours do not fit on the screen. */
export function openingMinute({
	starts,
	now,
	visible
}: {
	/** Where the blocks start. */
	starts: readonly number[];
	/** Only when today is among the days. */
	now?: number;
	/** How many minutes fit on the screen. */
	visible: number;
}): number {
	const ROOM = 30;
	const first = Math.min(...starts, now ?? DAY, starts.length === 0 ? 210 : DAY) - ROOM;
	// Two hours below now show what is next.
	const lowest = now === undefined ? 0 : now + 2 * 60 - visible;
	return Math.max(0, Math.min(DAY - visible, Math.max(first, lowest)));
}

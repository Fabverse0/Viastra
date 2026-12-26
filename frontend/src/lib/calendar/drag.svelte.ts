import type { Attachment } from 'svelte/attachments';
import { on } from 'svelte/events';
import { DAY, SNAP, snap } from './hours';
import type { Slot } from './moves';

export type Place = 'hours' | 'whole' | 'month';

/** What is being dragged. */
export type Source = {
	/** The entry that is dimmed where it was. */
	key?: string;
	title: string;
	areaId: string | null;
	/** In minutes. */
	length: number;
	accepts: (place: Place) => boolean;
	/** Where the part that was grabbed starts, counted from the start of the whole. */
	offset?: number;
};

type Drop = (slot: Slot) => unknown;
type Active = {
	mode: 'move' | 'resize' | 'new';
	source: Source;
	slot?: Slot;
	/** Where the pointer is, for the label that follows it. */
	x: number;
	y: number;
};

/** Less than this is a click. */
const THRESHOLD = 6;
/** So close to the edge of the hours they start to scroll. */
const EDGE = 48;
const MENU = 56;

/**
 * Drags with a mouse. A finger scrolls instead, and everything here can be done in a form too.
 * Elements say what they are with data-hours, data-whole or data-month and the date.
 */
export class Drag {
	active = $state.raw<Active>();

	/** The slot on one day, to draw what would be there. */
	at(day: string, place: Place): (Active & { slot: Slot }) | undefined {
		const { active } = this;
		if (!active?.slot || active.slot.date !== day) return undefined;
		const { start } = active.slot;
		const target = start === undefined ? 'month' : start === null ? 'whole' : 'hours';
		return target === place ? { ...active, slot: active.slot } : undefined;
	}

	/** Moves something to another place. Null for what cannot be moved. */
	move =
		(source: () => Source | null, drop: Drop): Attachment<HTMLElement> =>
		(element) =>
			on(element, 'pointerdown', (event) => {
				const item = source();
				if (!item || (event.target as Element).closest('[data-still]')) return;
				const grabbed = element.dataset.block
					? minuteIn(element.getBoundingClientRect(), event.clientY, Number(element.dataset.block))
					: SNAP;
				this.#follow(event, 'move', item, drop, (x, y) => {
					const found = findPlace(x, y);
					if (!found || !item.accepts(found.place)) return undefined;
					const { place, date, box } = found;
					if (place === 'month') return { date };
					if (place === 'whole') return { date, start: null };
					const start = snap(minuteIn(box, y, DAY) - grabbed - (item.offset ?? 0));
					// At least a quarter stays on the day that is pointed at.
					return { date, start: Math.max(-(item.offset ?? 0), Math.min(DAY - SNAP, start)) };
				});
			});

	/** Pulls the end of a block. */
	resize =
		(
			source: () => Source & { slot: (day: string, minute: number) => Slot },
			drop: Drop
		): Attachment<HTMLElement> =>
		(element) =>
			on(element, 'pointerdown', (event) => {
				const item = source();
				event.stopPropagation();
				this.#follow(event, 'resize', item, drop, (x, y) => {
					const found = findPlace(x, y);
					if (found?.place !== 'hours') return undefined;
					return item.slot(found.date, snap(minuteIn(found.box, y, DAY)));
				});
			});

	/** Draws something new on the empty hours of a day. */
	draw =
		(date: () => string, drop: Drop): Attachment<HTMLElement> =>
		(element) =>
			on(element, 'pointerdown', (event) => {
				if (event.target !== element) return;
				const minute = (y: number) => minuteIn(element.getBoundingClientRect(), y, DAY);
				const from = Math.floor(minute(event.clientY) / SNAP) * SNAP;
				const source = { title: '', areaId: null, length: SNAP, accepts: () => true };
				this.#follow(event, 'new', source, drop, (_, y) => {
					const to = Math.max(0, Math.min(DAY, snap(minute(y))));
					const start = Math.min(from, to);
					return { date: date(), start, end: Math.max(from, to, start + SNAP) };
				});
			});

	/** Leaves it where it was dropped until the data on screen agrees. */
	async #finish(drop: Drop) {
		const slot = this.active?.slot;
		try {
			if (slot) await drop(slot);
		} finally {
			this.active = undefined;
		}
	}

	#follow(
		down: PointerEvent,
		mode: Active['mode'],
		source: Source,
		drop: Drop,
		slotAt: (x: number, y: number) => Slot | undefined
	) {
		if (down.pointerType !== 'mouse' || down.button !== 0 || this.active) return;
		let [x, y] = [down.clientX, down.clientY];
		let frame = 0;
		const update = () => (this.active = { mode, source, x, y, slot: slotAt(x, y) });
		const scroll = () => {
			if (scrollNear(x, y)) update();
			frame = requestAnimationFrame(scroll);
		};
		const stops: (() => void)[] = [];
		const stop = () => {
			cancelAnimationFrame(frame);
			for (const remove of stops) remove();
		};
		stops.push(
			on(window, 'pointermove', (event) => {
				[x, y] = [event.clientX, event.clientY];
				if (!this.active) {
					if (Math.hypot(x - down.clientX, y - down.clientY) < THRESHOLD) return;
					frame = requestAnimationFrame(scroll);
				}
				update();
			}),
			on(window, 'pointerup', () => {
				stop();
				if (!this.active) return;
				swallowClick();
				void this.#finish(drop);
			}),
			on(window, 'pointercancel', () => {
				stop();
				this.active = undefined;
			}),
			on(
				window,
				'keydown',
				(event) => {
					if (event.key !== 'Escape' || !this.active) return;
					event.preventDefault();
					stop();
					swallowClick();
					this.active = undefined;
				},
				{ capture: true }
			)
		);
	}
}

const minuteIn = (box: DOMRect, y: number, minutes: number) =>
	((y - box.top) / box.height) * minutes;

function findPlace(x: number, y: number) {
	for (const element of document.elementsFromPoint(x, y)) {
		if (!(element instanceof HTMLElement)) continue;
		const { hours, whole, month } = element.dataset;
		const box = element.getBoundingClientRect();
		if (hours) return { place: 'hours' as const, date: hours, box };
		if (whole) return { place: 'whole' as const, date: whole, box };
		if (month) return { place: 'month' as const, date: month, box };
	}
	return undefined;
}

/** Scrolls the hours, or else the page, when the pointer is near an edge. Says whether it moved. */
function scrollNear(x: number, y: number): boolean {
	const hours = document
		.elementsFromPoint(x, y)
		.map((element) => element.closest<HTMLElement>('[data-scroller]'))
		.find((element) => element !== null);
	const box = hours ?? document.documentElement;
	const { top, bottom } = hours?.getBoundingClientRect() ?? { top: 0, bottom: innerHeight };
	// The names of the days stay at the top of the hours, and the menu at the top of the page.
	const head = hours ? (hours.firstElementChild?.clientHeight ?? 0) : MENU;
	const near = y < top + head + EDGE ? y - top - head - EDGE : Math.max(0, y - bottom + EDGE);
	if (near === 0) return false;
	const before = box.scrollTop;
	box.scrollTop += near / 4;
	return box.scrollTop !== before;
}

/** The browser sends a click after the button is let go, which would open what was dragged. */
function swallowClick() {
	const remove = on(
		window,
		'click',
		(event) => {
			event.preventDefault();
			event.stopPropagation();
		},
		{ capture: true }
	);
	setTimeout(remove);
}

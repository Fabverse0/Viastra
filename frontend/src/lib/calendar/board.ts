import { createContext } from 'svelte';
import type { Area } from '#lib/api/areas.js';
import type { Drag, Source } from './drag.svelte';
import type { Entry } from './entries';
import type { Slot } from './moves';
import type { Ticks } from './ticks.svelte';

/** What every part of the calendar shares. */
export type Board = {
	readonly today: string;
	areaOf: (item: { areaId: string | null }) => Area | undefined;
	/** Opens the form of an entry, or the page of a goal. */
	open: (entry: Entry, day: string) => void;
	ticks: Ticks;
	drag: Drag;
	sourceOf: (entry: Entry, offset?: number) => Source | null;
	drop: (entry: Entry, slot: Slot) => Promise<void>;
};

const [getBoard, setBoard] = createContext<Board>();
export { getBoard, setBoard };

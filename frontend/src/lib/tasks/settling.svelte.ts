import { quartInOut } from 'svelte/easing';
import { SvelteMap } from 'svelte/reactivity';
import type { AnimationConfig } from 'svelte/animate';
import { dayItemKey, type DayItem } from './day';

/** How long a task that was just ticked keeps its place, so that one can see it happen. */
export const HOLD_MS = 800;
const MOVE_MS = 260;

/** Tasks that were just ticked. Lists leave them where they are until they are let go. */
export class Settling {
	#held = new SvelteMap<string, DayItem>();
	#released = -Infinity;

	has = (key: string): boolean => this.#held.has(key);

	/** For lists with one row for each task, whichever of its occurrences was ticked. */
	holdsTask = (taskId: string): boolean => this.items.some(({ task }) => task.id === taskId);

	/** Also those that the server no longer lists, because they are done. */
	get items(): DayItem[] {
		return [...this.#held.values()];
	}

	hold(item: DayItem) {
		this.#held.set(dayItemKey(item), item);
	}

	letGo(id: string) {
		if (this.#held.delete(id)) this.#released = performance.now();
	}

	/** Forgets a tick that was taken back or that failed. Nothing moves then. */
	drop(id: string) {
		this.#held.delete(id);
	}

	/** Moves rows only right after one was let go, not when other data arrives. */
	slide = (_: Element, { from, to }: { from: DOMRect; to: DOMRect }): AnimationConfig => {
		const [x, y] = [from.left - to.left, from.top - to.top];
		return {
			duration: performance.now() - this.#released < 100 ? MOVE_MS : 0,
			easing: quartInOut,
			css: (_t, u) => `transform: translate(${u * x}px, ${u * y}px)`
		};
	};
}

export const settling = new Settling();

/** Adds the ticked tasks to a list of open ones that has already lost them. */
export function withHeld<Item extends { id: string }>(
	tasks: Item[],
	held: DayItem[],
	belongs: (item: DayItem) => boolean
): (Item | DayItem['task'])[] {
	const result: (Item | DayItem['task'])[] = [...tasks];
	for (const item of held) {
		if (belongs(item) && !result.some(({ id }) => id === item.task.id)) result.push(item.task);
	}
	return result;
}

/** Remembers the order of a list, so that new data does not move a task that is being held. */
export class Places {
	#before: string[] = [];

	keep<Item>(items: Item[], idOf: (item: Item) => string, isHeld: (id: string) => boolean): Item[] {
		const placeOf = (item: Item) => this.#before.indexOf(idOf(item));
		const kept = items.filter((item) => isHeld(idOf(item)) && placeOf(item) >= 0);
		const result = items.filter((item) => !kept.includes(item));
		for (const item of kept.sort((one, other) => placeOf(one) - placeOf(other))) {
			result.splice(placeOf(item), 0, item);
		}
		this.#before = result.map(idOf);
		return result;
	}
}

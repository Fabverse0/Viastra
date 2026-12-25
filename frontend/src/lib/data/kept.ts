import { createContext, onDestroy } from 'svelte';

const [getChecks, setChecks] = createContext<Map<string, () => boolean>>();

/**
 * Lets the rows of a list say that they hold changes. Call it while the list starts. Returns
 * whether a row does.
 */
export function watchRows(): (id: string) => boolean {
	const checks = new Map<string, () => boolean>();
	setChecks(checks);
	return (id) => checks.get(id)?.() ?? false;
}

/** Keeps this row in its list for as long as it holds changes. Call it while the row starts. */
export function keepWhile(id: string, hasChanges: () => boolean) {
	const checks = getChecks();
	checks.set(id, hasChanges);
	onDestroy(() => {
		if (checks.get(id) === hasChanges) checks.delete(id);
	});
}

/** Puts rows that hold changes back where they were, when they are no longer in the new list. */
export function withKept<Item extends { id: string }>(
	before: Item[],
	after: Item[],
	isKept: (id: string) => boolean
): Item[] {
	const items = [...after];
	for (const [index, item] of before.entries()) {
		if (items.some(({ id }) => id === item.id) || !isKept(item.id)) continue;
		// Behind the nearest row above it that is still there.
		const above = before.slice(0, index).map(({ id }) => id);
		items.splice(items.findLastIndex(({ id }) => above.includes(id)) + 1, 0, item);
	}
	return items;
}

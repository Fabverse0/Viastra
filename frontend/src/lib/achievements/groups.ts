/** Expects the newest first, as the server sends them. */
export function groupByYear<Item extends { date: string }>(
	items: Item[]
): { year: string; items: Item[] }[] {
	return [...Map.groupBy(items, ({ date }) => date.slice(0, 4))].map(([year, items]) => ({
		year,
		items
	}));
}

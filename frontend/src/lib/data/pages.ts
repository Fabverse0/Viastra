/** Loads the first pages of a list as one, so that loading it again keeps what was opened. */
export async function collectPages<Page extends { nextCursor: string | null }, Item>(
	count: number,
	load: (cursor?: string) => Promise<Page>,
	read: (page: Page) => Item[]
): Promise<{ items: Item[]; hasMore: boolean }> {
	const items: Item[] = [];
	let cursor: string | undefined;
	for (let opened = 0; opened < count; opened++) {
		const page = await load(cursor);
		items.push(...read(page));
		if (page.nextCursor === null) return { items, hasMore: false };
		cursor = page.nextCursor;
	}
	return { items, hasMore: true };
}

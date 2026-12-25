/** Reads tags from text with commas. The first spelling wins, as in the backend. */
export function parseTags(text: string): string[] {
	const tags = new Map<string, string>();
	for (const tag of text.split(',').map((part) => part.trim())) {
		const key = tag.toLowerCase();
		if (tag && !tags.has(key)) tags.set(key, tag);
	}
	return [...tags.values()];
}

import { linkMarkdown, type LinkType } from '#lib/api/links.js';
import type { Note } from '#lib/api/notes.js';

export type Fields = Pick<Note, 'title' | 'body'>;
export function changes(stored: Fields, form: Fields) {
	const patch: Partial<Fields> = {};
	if (stored.title !== form.title) patch.title = form.title;
	if (stored.body !== form.body) patch.body = form.body;
	return patch;
}

export function insertLink(
	body: string,
	start: number,
	end: number,
	item: { type: LinkType; id: string; title: string | null }
) {
	const label = body.slice(start, end).trim() || item.title || '';
	const link = linkMarkdown(item.type, item.id, label);
	return { body: body.slice(0, start) + link + body.slice(end), caret: start + link.length };
}

import type { InboxItem, InboxResultType } from '#lib/api/inbox.js';

const maxTitle = 200;

/** Proposes a title and content for what an inbox item becomes. */
export function splitThought(thought: string): { title: string; content: string } {
	const text = thought.replace(/\r\n?/g, '\n').trim();
	const [firstLine, ...rest] = text.split('\n');
	const line = firstLine.replace(/\s+/g, ' ').trim();
	const characters = [...line];
	if (characters.length <= maxTitle) return { title: line, content: rest.join('\n').trim() };

	const cut = characters.slice(0, maxTitle).join('');
	const lastSpace = cut.lastIndexOf(' ');
	return { title: lastSpace > 0 ? cut.slice(0, lastSpace) : cut, content: text };
}

export type SortForm = { type: InboxResultType; title: string; content: string };

export function sortForm({ content }: InboxItem): SortForm {
	return { type: 'task', ...splitThought(content) };
}

/** What differs from the proposal. */
export function sortChanges(item: InboxItem, form: SortForm): Partial<SortForm> {
	const proposal = sortForm(item);
	return {
		...(form.type !== proposal.type && { type: form.type }),
		...(form.title !== proposal.title && { title: form.title }),
		...(form.content !== proposal.content && { content: form.content })
	};
}

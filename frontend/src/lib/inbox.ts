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

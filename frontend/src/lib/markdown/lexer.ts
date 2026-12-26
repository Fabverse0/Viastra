import { Marked, type MarkedToken, type Token } from 'marked';

type Wiki = { type: 'wiki'; raw: string; kind: string; id: string; text: string };
const markdown = new Marked({
	// A line ends where Enter was pressed, as people writing on a phone expect.
	breaks: true,
	extensions: [
		{
			name: 'wiki',
			level: 'inline',
			start: (source) => source.indexOf('[['),
			tokenizer(source): Wiki | undefined {
				const match =
					/^\[\[([a-z_]{1,32}):([\da-fA-F]{8}-(?:[\da-fA-F]{4}-){3}[\da-fA-F]{12})(?:\\?\|([^\r\n[\]]*))?\]\]/.exec(
						source
					);
				if (match)
					return {
						type: 'wiki',
						raw: match[0],
						kind: match[1],
						id: match[2].toLowerCase(),
						text: match[3] ?? ''
					};
			}
		}
	]
});

// This lexer is private: wiki is the only extension it can emit, including inside nested tokens.
export function nodes(tokens: Token[]) {
	return tokens as (MarkedToken | Wiki)[];
}

/** Far more brackets than a written note has. marked gets slow on them, see the test. */
const maxBrackets = 3000;

export function lex(source: string): Token[] {
	// A code token keeps the line breaks of a text that is shown as written.
	const asWritten: Token[] = [{ type: 'code', raw: source, text: source }];
	if (source.split('[').length - 1 > maxBrackets) return asWritten;
	try {
		return markdown.lexer(source);
	} catch {
		// Even exceptionally deep Markdown must leave the editor usable.
		return asWritten;
	}
}

export function destination(href: string) {
	if (/[\s\\]/.test(href)) return;
	if (/^(https?:\/\/|mailto:)/i.test(href) && URL.canParse(href)) return { href, external: true };
	if (!href.startsWith('/') || href.startsWith('//')) return;
	const path = new URL(href, 'https://local.invalid').pathname;
	if (
		/^\/(?:(?:tasks|notes|goals|log|achievements)(?:\/[\w-]+)?|(?:reviews|vision)(?:\/[\w-]+\/[\w-]+)?|timeline|settings|inbox|calendar)?\/?$/.test(
			path
		)
	) {
		return { href, external: false };
	}
}

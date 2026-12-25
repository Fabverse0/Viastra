import type { Token, Tokens } from 'marked';
import { lex, nodes } from './lexer';

/** The words that Markdown shows, on one line, for a short preview of a text. */
export function plainText(source: string): string {
	return words(lex(source)).replace(/\s+/g, ' ').trim();
}

function words(tokens: Token[]): string {
	return nodes(tokens)
		.map((node) => {
			switch (node.type) {
				case 'wiki':
					return node.text;
				case 'html':
					return node.raw;
				case 'code':
					return ` ${node.text} `;
				case 'list':
					return node.items.map((item) => ` ${words(item.tokens)} `).join('');
				case 'table':
					return [node.header, ...node.rows]
						.flat()
						.map((cell) => ` ${words(cell.tokens)} `)
						.join('');
				case 'paragraph':
				case 'heading':
				case 'blockquote':
					return ` ${words(node.tokens ?? [])} `;
				case 'br':
				case 'hr':
				case 'space':
				case 'def':
				case 'checkbox':
					return ' ';
				default: {
					// What is left is inline: emphasis, links, images, code and plain text.
					const inline = node as Tokens.Generic;
					return inline.tokens?.length ? words(inline.tokens) : String(inline.text ?? inline.raw);
				}
			}
		})
		.join('');
}

import type { Token, Tokens } from 'marked';
import type { Achievement } from '#lib/api/achievements.js';
import { lex, nodes } from '#lib/markdown/lexer.js';
import { siteName } from './evidence';

/** The longest post that LinkedIn accepts. */
export const MAX_POST = 3000;

function inline(tokens: Token[]): string {
	return nodes(tokens)
		.map((node) => {
			if (node.type === 'br') return '\n';
			if (node.type === 'checkbox') return '';
			const { tokens, text, raw } = node as Tokens.Generic;
			return tokens?.length ? inline(tokens) : String(text ?? raw);
		})
		.join('');
}

function list({ items, ordered, start }: Tokens.List): string {
	return items
		.map((item, index) => {
			const mark = ordered ? `${Number(start || 1) + index}. ` : '- ';
			const indent = ' '.repeat(mark.length);
			return mark + blocks(item.tokens).join('\n').replaceAll('\n', `\n${indent}`);
		})
		.join('\n');
}

function blocks(tokens: Token[]): string[] {
	return nodes(tokens)
		.map((node) => {
			switch (node.type) {
				case 'space':
				case 'hr':
				case 'def':
				case 'checkbox':
					return '';
				case 'code':
					return node.text;
				case 'list':
					return list(node);
				case 'blockquote':
					return blocks(node.tokens).join('\n\n');
				case 'table':
					return [node.header, ...node.rows]
						.map((row) => row.map((cell) => inline(cell.tokens)).join(', '))
						.join('\n');
				default:
					return inline([node]).trim();
			}
		})
		.filter(Boolean);
}

/** Markdown as text for a place that has no Markdown. Keeps paragraphs and lists. */
export function plainBlocks(source: string): string {
	return blocks(lex(source)).join('\n\n');
}

/** Only what is stored, in the order of the page. */
export function postText({
	title,
	description,
	evidence
}: Pick<Achievement, 'title' | 'description' | 'evidence'>): string {
	const links = evidence.map(({ label, url }) =>
		label === siteName(url) ? url : `${label}: ${url}`
	);
	return [title, plainBlocks(description), links.join('\n')].filter(Boolean).join('\n\n');
}

/**
 * Resolves to whether the text was copied. When the browser refuses, the text in the field is
 * selected, so that it can be copied by hand.
 */
export async function copyText(
	text: string,
	field: Pick<HTMLTextAreaElement, 'focus' | 'select'>,
	{
		clipboard = globalThis.navigator?.clipboard,
		command = () => document.execCommand('copy')
	}: { clipboard?: Pick<Clipboard, 'writeText'>; command?: () => boolean } = {}
): Promise<boolean> {
	try {
		if (clipboard) {
			await clipboard.writeText(text);
			return true;
		}
	} catch {
		// The older way below needs no permission.
	}
	field.focus();
	field.select();
	try {
		return command();
	} catch {
		return false;
	}
}

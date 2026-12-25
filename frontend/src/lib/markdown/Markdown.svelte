<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import type { Token } from 'marked';
	import { destination, lex, nodes } from './lexer';
	import { itemHref, itemTitle, type Target } from '#lib/notes/targets.js';

	let { source, targets = [] }: { source: string; targets?: Target[] } = $props();
	const tokens = $derived(lex(source));
	const index = $derived(new Map(targets.map((item) => [item.type + ':' + item.id, item])));
</script>

{#snippet render(children: Token[], depth = 0, insideLink = false)}
	{#each nodes(children) as node, i (i)}
		{#if depth > 32}
			{node.raw}
		{:else if node.type === 'paragraph'}
			<p>{@render render(node.tokens, depth + 1)}</p>
		{:else if node.type === 'heading'}
			<svelte:element this={'h' + Math.min(node.depth + 2, 6)}>
				{@render render(node.tokens, depth + 1)}
			</svelte:element>
		{:else if node.type === 'strong'}
			<strong>{@render render(node.tokens, depth + 1, insideLink)}</strong>
		{:else if node.type === 'em'}
			<em>{@render render(node.tokens, depth + 1, insideLink)}</em>
		{:else if node.type === 'del'}
			<del>{@render render(node.tokens, depth + 1, insideLink)}</del>
		{:else if node.type === 'blockquote'}
			<blockquote>{@render render(node.tokens, depth + 1)}</blockquote>
		{:else if node.type === 'br'}
			<br />
		{:else if node.type === 'hr'}
			<hr />
		{:else if node.type === 'code'}
			<pre><code>{node.text}</code></pre>
		{:else if node.type === 'codespan'}
			<code>{node.text}</code>
		{:else if node.type === 'list'}
			<svelte:element
				this={node.ordered ? 'ol' : 'ul'}
				start={node.ordered ? Number(node.start) : undefined}
			>
				{#each node.items as item, j (j)}
					<li>{@render render(item.tokens, depth + 1)}</li>
				{/each}
			</svelte:element>
		{:else if node.type === 'table'}
			<table>
				<thead>
					<tr>
						{#each node.header as cell, j (j)}<th>
								{@render render(cell.tokens, depth + 1)}
							</th>{/each}
					</tr>
				</thead>
				<tbody>
					{#each node.rows as row, j (j)}<tr>
							{#each row as cell, k (k)}<td>{@render render(cell.tokens, depth + 1)}</td>{/each}
						</tr>{/each}
				</tbody>
			</table>
		{:else if node.type === 'wiki'}
			{const target = $derived(index.get(node.kind + ':' + node.id))}
			{const label = $derived(node.text || (target ? itemTitle(target) : m.markdown_missing()))}
			{#if target && !insideLink}
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
				<a href={itemHref(target)}>{label}</a>
			{:else}{label}{/if}
		{:else if node.type === 'link' || node.type === 'image'}
			{const link = $derived(destination(node.href))}
			{#snippet label()}
				{#if node.type === 'link' && node.tokens.length}
					{@render render(node.tokens, depth + 1, true)}
				{:else}{node.text || (node.type === 'image' ? m.markdown_image() : node.href)}{/if}
			{/snippet}
			{#if link && !insideLink}
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
				<a href={link.href} rel={link.external ? 'noopener noreferrer' : undefined}>
					{@render label()}
				</a>
			{:else}{@render label()}{/if}
		{:else if node.type === 'text' && node.tokens}
			{@render render(node.tokens, depth + 1, insideLink)}
		{:else if node.type === 'escape' || node.type === 'text'}
			{node.text}
		{:else if node.type === 'html' && node.block}
			<p class="as-written">{node.raw.trimEnd()}</p>
		{:else if node.type !== 'space' && node.type !== 'def'}
			{node.raw}
		{/if}
	{/each}
{/snippet}

<div class="markdown">{@render render(tokens)}</div>

<style>
	.markdown {
		overflow-wrap: anywhere;
		line-height: 1.7;
	}
	.markdown :global(:is(p, blockquote, ul, ol, pre, hr, table):not(:last-child)) {
		margin-bottom: 1em;
	}
	.markdown :global(:is(h3, h4, h5, h6)) {
		font-weight: 700;
		letter-spacing: -0.02em;
		line-height: 1.35;
		margin-block: 1em 0.45em;
	}
	.markdown :global(:is(h3, h4, h5, h6):first-child) {
		margin-top: 0;
	}
	.markdown :global(h3) {
		font-size: 1.5rem;
	}
	.markdown :global(h4) {
		font-size: 1.2rem;
	}
	.as-written {
		white-space: pre-wrap;
	}
	.markdown :global(a) {
		text-decoration: underline;
		text-underline-offset: 0.2em;
	}
	.markdown :global(:is(code, pre)) {
		font: inherit;
		white-space: pre-wrap;
		background: var(--color-wash);
		border-radius: 5px;
	}
	.markdown :global(pre) {
		padding: 0.75em;
	}
	.markdown :global(blockquote) {
		border-inline-start: 3px solid var(--color-hairline);
		padding-left: 1em;
	}
	.markdown :global(ol) {
		list-style: decimal;
		padding-inline-start: 1.6em;
	}
	.markdown :global(ul) {
		list-style: disc;
		padding-inline-start: 1.4em;
	}
	.markdown :global(table) {
		table-layout: fixed;
		width: 100%;
	}
	.markdown :global(:is(td, th)) {
		text-align: start;
		border-bottom: 1px solid var(--color-hairline);
		padding-block: 0.4em;
	}
</style>

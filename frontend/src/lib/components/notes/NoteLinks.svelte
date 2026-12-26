<script lang="ts">
	import type { LinkList, ItemLinks } from '#lib/api/links.js';
	import { itemHref, itemTitle, itemType } from '#lib/notes/targets.js';
	import { m } from '#lib/paraglide/messages.js';
	/** Only notes, daily logs and reviews have text that can link to something. */
	let { data, outgoing = true }: { data: ItemLinks; outgoing?: boolean } = $props();
</script>

{#snippet column(title: string, list: LinkList)}
	<section>
		<h2 class="text-heading">{title}</h2>
		<ul class="mt-2">
			{#each list.items as item (item.type + item.id)}
				<li>
					<!-- itemHref resolves the address. -->
					<!-- eslint-disable svelte/no-navigation-without-resolve -->
					<a
						class="flex min-h-12 flex-wrap items-baseline gap-x-2 py-3 wrap-anywhere"
						href={itemHref(item)}
					>
						<span class="text-sm text-ink-soft">{itemType(item)}</span>
						<span class="font-semibold underline underline-offset-4">{itemTitle(item)}</span>
						{#if item.archived}<span class="chip">{m.tasks_archived()}</span>{/if}
					</a>
					<!-- eslint-enable svelte/no-navigation-without-resolve -->
				</li>
			{:else}
				<li class="text-sm text-ink-soft">{m.note_no_links()}</li>
			{/each}
		</ul>
		{#if list.hasMore}<p>{m.note_limited()}</p>{/if}
	</section>
{/snippet}
<div class="card @container">
	<div class={['grid gap-5', { '@xl:grid-cols-2': outgoing }]}>
		{#if outgoing}{@render column(m.note_links(), data.links)}{/if}
		{@render column(m.note_backlinks(), data.backlinks)}
	</div>
</div>

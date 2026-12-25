<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { listNotes } from '#lib/api/notes.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import type { Loaded } from '#lib/data/resource.svelte.js';
	import { focusAfterRetry } from '#lib/notes/focus.svelte.js';
	import { usePages } from '#lib/notes/pagination.js';
	import { typingPause } from '#lib/notes/pause.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { m } from '#lib/paraglide/messages.js';
	let {
		q,
		archived,
		clear,
		showActive
	}: { q: string; archived: boolean; clear: () => void; showActive: () => void } = $props();
	const dates = $derived(
		new Intl.DateTimeFormat(getLocale() === 'en' ? 'en-GB' : 'id-ID', {
			day: 'numeric',
			month: 'short',
			year: 'numeric',
			timeZone: page.data.user?.timeZone
		})
	);
	const { resource, more } = usePages(
		async (cursor, signal) => {
			const filters = { q, archived, cursor };
			if (q && !cursor) {
				await typingPause(signal);
			}
			return listNotes(filters, { signal });
		},
		(p) => p.notes
	);
</script>

<div class="min-h-64" tabindex="-1" {@attach focusAfterRetry(resource)}>
	<Loadable {resource}>
		{#snippet children({ items, hasMore }: Loaded<typeof resource>)}
			{#if items.length}
				<ul class="grid gap-3.5 md:grid-cols-2">
					{#each items as item (item.id)}
						<li class="min-w-0">
							<a
								class="card flex h-full flex-col gap-2 wrap-anywhere"
								id={'entry-' + item.id}
								href={resolve('/(app)/notes/[id]', { id: item.id })}
							>
								<h2 class="text-heading">{item.title}</h2>
								{#if item.excerpt}<p class="text-ink-soft mb-2">{item.excerpt}</p>{/if}
								<time class="text-ink-soft mt-auto text-sm tabular-nums" datetime={item.updatedAt}>
									{m.note_updated({ date: dates.format(new Date(item.updatedAt)) })}
								</time>
							</a>
						</li>
					{/each}
				</ul>
				{#if hasMore}
					<button class="button mt-4" aria-disabled={resource.loading} onclick={more}>
						{resource.loading ? m.loading() : m.load_more()}
					</button>
					<!-- The alert at the top of the list is out of sight from here. -->
					{#if resource.error !== undefined}
						<p class="mt-2 text-late">{m.stale_data()}</p>
					{/if}
				{/if}
			{:else}
				<div class="card" role="status">
					<EmptyState text={q ? m.note_none() : archived ? m.archive_empty() : m.note_empty()}>
						{#if q}<button class="button" onclick={clear}>{m.note_clear()}</button>
						{:else if archived}<button class="button" onclick={showActive}>{m.note_active()}</button>
						{:else}<a class="button" href={resolve('/(app)/notes/[id]', { id: 'new' })}>
								{m.note_write()}
							</a>{/if}
					</EmptyState>
				</div>
			{/if}
		{/snippet}
	</Loadable>
</div>

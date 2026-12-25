<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createInboxItem, listInbox, type InboxFilters } from '#lib/api/inbox.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import InboxRow from '#lib/components/InboxRow.svelte';
	import Loadable from '#lib/components/Loadable.svelte';
	import PageTitle from '#lib/components/PageTitle.svelte';
	import { collectPages } from '#lib/data/pages.js';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';

	const views: { status: NonNullable<InboxFilters['status']>; label: () => string }[] = [
		{ status: 'pending', label: m.inbox_pending },
		{ status: 'processed', label: m.inbox_processed },
		{ status: 'archived', label: m.tasks_archived }
	];
	const view = $derived(
		views.find(({ status }) => status === page.url.searchParams.get('view')) ?? views[0]
	);
	let pages = $state(1);

	const items = useResource((signal) => {
		const { status } = view;
		return collectPages(
			pages,
			(cursor) => listInbox({ status, cursor }, { signal }),
			(one) => one.items
		);
	});

	const action = new Action();
	let content = $state('');
	let saved = $state(false);
	guardUnsaved(() => content.trim() !== '');

	function show(status: string) {
		pages = 1;
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/inbox')}?view=${status}`, { replace: true, reset: false });
	}

	async function add(event: SubmitEvent) {
		event.preventDefault();
		const sent = content;
		saved = false;
		saved = await action.run(() => createInboxItem({ content: sent }));
		// Keeps what was typed meanwhile.
		if (saved && content === sent) content = '';
	}
</script>

<div class="max-w-2xl">
	<PageTitle title={m.nav_inbox()} />
	<form onsubmit={add} class="mt-4">
		<label for="inbox-new">{m.inbox_new()}</label>
		<textarea id="inbox-new" class="field" rows="3" required maxlength="10000" bind:value={content}
		></textarea>
		<button class="button mt-2" disabled={action.pending || content.trim() === ''}>
			{action.pending ? m.saving() : m.inbox_add()}
		</button>
		<p role="status" class="mt-2">{saved && content === '' ? m.saved() : ''}</p>
		<ErrorNote error={action.error} />
	</form>

	<div class="mt-4 max-w-xs">
		<label for="inbox-view">{m.tasks_filter_status()}</label>
		<select
			id="inbox-view"
			class="field"
			value={view.status}
			onchange={(event) => show(event.currentTarget.value)}
		>
			{#each views as { status, label } (status)}
				<option value={status}>{label()}</option>
			{/each}
		</select>
	</div>

	<section class="mt-6">
		<h2 class="sr-only">{view.label()}</h2>
		<Loadable resource={items}>
			{#snippet children({ items: rows, hasMore }: Loaded<typeof items>)}
				<ul aria-busy={items.loading}>
					{#each rows as item (item.id)}
						<InboxRow {item} />
					{:else}
						<li class="py-3 text-muted-foreground">{m.inbox_empty()}</li>
					{/each}
				</ul>
				{#if hasMore}
					<button
						type="button"
						class="button mt-4"
						disabled={items.loading}
						onclick={() => pages++}
					>
						{m.load_more()}
					</button>
				{/if}
			{/snippet}
		</Loadable>
	</section>
</div>

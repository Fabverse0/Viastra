<script lang="ts">
	import { SvelteSet } from 'svelte/reactivity';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { createInboxItem, listInbox, type InboxFilters, type InboxItem } from '#lib/api/inbox.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import InboxRow from '#lib/components/InboxRow.svelte';
	import PagedList from '#lib/components/PagedList.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';

	type Status = NonNullable<InboxFilters['status']>;
	const views: { status: Status; label: () => string; tab?: () => string }[] = [
		{ status: 'pending', label: m.inbox_pending },
		{ status: 'processed', label: m.inbox_processed, tab: m.inbox_processed_short },
		{ status: 'archived', label: m.tasks_archived }
	];
	const view = $derived(
		views.find(({ status }) => status === page.url.searchParams.get('view')) ?? views[0]
	);
	const visited = new SvelteSet<Status>();
	$effect(() => void visited.add(view.status));

	const action = new Action();
	let content = $state('');
	let saved = $state(false);
	guardUnsaved(() => content.trim() !== '');

	function show(status: string) {
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/inbox')}?view=${status}`, { replace: true, reset: false });
	}

	function load(status: Status) {
		return (cursor: string | undefined, signal: AbortSignal) =>
			listInbox({ status, cursor }, { signal });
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

<PageHeader title={m.nav_inbox()} />

<div class="grid items-start gap-3.5 lg:grid-cols-12">
	<form onsubmit={add} class="card lg:col-span-5">
		<label for="inbox-new" class="mb-2 block text-heading">{m.inbox_new()}</label>
		<textarea id="inbox-new" class="field" rows="2" required maxlength="10000" bind:value={content}
		></textarea>
		<button
			class="button-solid mt-2.5 aria-disabled:opacity-60 max-md:w-full"
			aria-disabled={action.pending}
		>
			{action.pending ? m.saving() : m.inbox_add()}
		</button>
		<p role="status" class="mt-2 empty:hidden">{saved && content === '' ? m.saved() : ''}</p>
		<ErrorNote error={action.error} />
	</form>

	<div class="grid min-w-0 gap-3.5 lg:col-span-7">
		<Tabs
			items={views.map(({ status, label, tab = label }) => ({ value: status, label: tab() }))}
			value={view.status}
			label={m.tasks_filter_status()}
			size="small"
			fill
			onchange={show}
		/>

		<section class="card" aria-labelledby="inbox-list">
			<h2 id="inbox-list" class="sr-only">{view.label()}</h2>
			{#each views as { status } (status)}
				{#if visited.has(status)}
					<!-- Hidden instead of removed, because a row may hold text that is not saved yet. -->
					<div hidden={status !== view.status}>
						<PagedList load={load(status)} empty={m.inbox_empty()}>
							{#snippet row(item: InboxItem)}
								<InboxRow {item} />
							{/snippet}
						</PagedList>
					</div>
				{/if}
			{/each}
		</section>
	</div>
</div>

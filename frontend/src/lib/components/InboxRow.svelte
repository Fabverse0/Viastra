<script lang="ts">
	import { resolve } from '$app/paths';
	import {
		patchInboxItem,
		processInboxItem,
		type InboxItem,
		type InboxResultType
	} from '#lib/api/inbox.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatMoment } from '#lib/dates.js';
	import { sortChanges, sortForm, splitThought } from '#lib/inbox.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';

	let { item }: { item: InboxItem } = $props();

	const types: Record<InboxResultType, () => string> = {
		task: m.inbox_task,
		note: m.inbox_note,
		achievement: m.inbox_achievement,
		wishlist_item: m.inbox_wish
	};
	const sources: Record<InboxItem['source'], (() => string) | undefined> = {
		app: undefined,
		telegram: m.inbox_from_telegram,
		mcp: m.inbox_from_mcp
	};

	const id = $props.id();
	const action = new Action();
	// Holds the answer to a change until the list is loaded again, which may fail.
	let current = $derived(item);
	const draft = useDraft(() => current, sortForm, sortChanges);

	const pending = $derived(current.archivedAt === null && current.processedAt === null);
	const typed = $derived(pending && ('title' in draft.changes || 'content' in draft.changes));
	const name = $derived(splitThought(current.content).title);
	const details = $derived(
		[formatMoment(current.createdAt), sources[current.source]?.()].filter(
			(detail) => detail !== undefined
		)
	);
	guardUnsaved(() => typed);

	function sort(event: SubmitEvent) {
		event.preventDefault();
		const { type, title, content } = draft.form;
		void action.run(async () => {
			current = await processInboxItem(item.id, { type, title: title.trim(), content });
		});
	}

	function setArchived(archived: boolean) {
		if (archived && typed && !confirm(m.inbox_archive_unsaved())) return;
		void action.run(async () => {
			current = await patchInboxItem(item.id, { archived });
		});
	}
</script>

{#snippet resultLink(href: string)}
	<!-- eslint-disable svelte/no-navigation-without-resolve -- Resolved by the caller. -->
	<a class="inline-flex min-h-11 items-center underline underline-offset-4" {href}>
		{m.inbox_open_result()}<span class="sr-only">: {name}</span>
	</a>
{/snippet}

<li class="border-b py-3">
	<p class="wrap-anywhere whitespace-pre-wrap">{current.content}</p>
	<p class="text-sm text-muted-foreground">{details.join(' · ')}</p>
	{#if current.resultType !== null}
		<p class="mt-1">
			{m.inbox_became({ type: types[current.resultType]() })}
			{#if current.resultId !== null && current.resultType === 'task'}
				{@render resultLink(resolve('/(app)/tasks/[id]', { id: current.resultId }))}
			{:else if current.resultId !== null && current.resultType === 'note'}
				{@render resultLink(resolve('/(app)/notes/[id]', { id: current.resultId }))}
			{/if}
		</p>
	{/if}
	<div class="flex flex-wrap items-start gap-2">
		{#if pending}
			<details class="min-w-0 flex-1 open:basis-full">
				<summary class="min-h-11 py-2">
					{m.inbox_sort()}<span class="sr-only">: {name}</span>
				</summary>
				<form onsubmit={sort} class="pb-3">
					<fieldset disabled={action.pending} class="min-w-0 space-y-4">
						<fieldset>
							<legend>{m.inbox_sort_as()}</legend>
							<div class="flex flex-wrap gap-x-6">
								{#each Object.entries(types) as [type, label] (type)}
									<label class="choice">
										<input type="radio" bind:group={draft.form.type} value={type} />
										{label()}
									</label>
								{/each}
							</div>
						</fieldset>
						<div>
							<label for="{id}-title">{m.task_title()}</label>
							<input
								id="{id}-title"
								class="field"
								bind:value={draft.form.title}
								required
								maxlength="200"
								autocomplete="off"
							/>
						</div>
						<div>
							<label for="{id}-content">{m.inbox_content()}</label>
							<textarea
								id="{id}-content"
								class="field"
								rows="4"
								maxlength="10000"
								bind:value={draft.form.content}></textarea>
						</div>
					</fieldset>
					<button class="button mt-4 aria-disabled:opacity-60" aria-disabled={action.pending}>
						{action.pending ? m.saving() : m.save()}
					</button>
				</form>
			</details>
		{/if}
		<button
			type="button"
			class="button aria-disabled:opacity-60"
			aria-disabled={action.pending}
			onclick={() => setArchived(current.archivedAt === null)}
		>
			{current.archivedAt === null ? m.archive() : m.restore()}<span class="sr-only">
				: {name}
			</span>
		</button>
	</div>
	<ErrorNote error={action.error} />
</li>

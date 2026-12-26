<script lang="ts">
	import { untrack } from 'svelte';
	import ArchiveIcon from 'phosphor-svelte/lib/ArchiveIcon';
	import { resolve } from '$app/paths';
	import {
		patchInboxItem,
		processInboxItem,
		type InboxItem,
		type InboxResultType
	} from '#lib/api/inbox.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { keepWhile } from '#lib/data/kept.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatMoment } from '#lib/dates.js';
	import { sortChanges, sortForm, splitThought } from '#lib/inbox.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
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

	let sorting = $state(false);
	const pending = $derived(current.archivedAt === null && current.processedAt === null);
	const typed = $derived(pending && ('title' in draft.changes || 'content' in draft.changes));
	const name = $derived(splitThought(current.content).title);
	const details = $derived(
		[formatMoment(current.createdAt), sources[current.source]?.()].filter(
			(detail) => detail !== undefined
		)
	);
	guardUnsaved(() => typed);
	keepWhile(
		untrack(() => item.id),
		() => typed
	);

	function choose(type: InboxResultType) {
		sorting = !sorting || draft.form.type !== type;
		draft.form.type = type;
	}

	async function sort(event: SubmitEvent) {
		event.preventDefault();
		const { type, title, content } = draft.form;
		const sorted = await action.run(async () => {
			current = await processInboxItem(item.id, { type, title: title.trim(), content });
		});
		// Without undo, because the backend cannot take an item back out of what it became.
		if (sorted) toast.show({ text: m.inbox_sorted({ type: types[type]() }) });
	}

	async function archive() {
		if (typed && !confirm(m.inbox_archive_unsaved())) return;
		const itemId = item.id;
		const archived = await action.run(async () => {
			current = await patchInboxItem(itemId, { archived: true });
		});
		if (!archived) return;
		toast.show({
			text: m.inbox_put_away(),
			undo: async () => {
				await patchInboxItem(itemId, { archived: false });
				await refreshAll();
			}
		});
	}

	function restore() {
		void action.run(async () => {
			current = await patchInboxItem(item.id, { archived: false });
		});
	}
</script>

{#snippet resultLink(href: string)}
	<!-- eslint-disable svelte/no-navigation-without-resolve -- Resolved by the caller. -->
	<a class="inline-flex min-h-11 items-center underline underline-offset-4" {href}>
		{m.inbox_open_result()}<span class="sr-only">: {name}</span>
	</a>
{/snippet}

<li class="border-b border-hairline py-4 first:pt-0 last:border-0 last:pb-0">
	<div class="flex items-start gap-3">
		<div class="min-w-0 flex-1">
			<p class="text-task wrap-anywhere whitespace-pre-wrap">{current.content}</p>
			<p class="mt-1 text-caption text-ink-soft">{details.join(' · ')}</p>
		</div>
		{#if current.archivedAt === null}
			<button
				type="button"
				class="icon-button -mt-1.5"
				aria-label="{m.archive()}: {name}"
				aria-disabled={action.pending}
				onclick={archive}
			>
				<ArchiveIcon weight="bold" size="1.25rem" aria-hidden="true" />
			</button>
		{:else}
			<button type="button" class="button" aria-disabled={action.pending} onclick={restore}>
				{m.restore()}<span class="sr-only">: {name}</span>
			</button>
		{/if}
	</div>
	{#if current.resultType !== null}
		<p class="mt-1 flex flex-wrap items-center gap-x-3">
			{m.inbox_became({ type: types[current.resultType]() })}
			{#if current.resultId !== null && current.resultType === 'task'}
				{@render resultLink(resolve('/(app)/tasks/[id]', { id: current.resultId }))}
			{:else if current.resultId !== null && current.resultType === 'note'}
				{@render resultLink(resolve('/(app)/notes/[id]', { id: current.resultId }))}
			{:else if current.resultId !== null && current.resultType === 'achievement'}
				{@render resultLink(resolve('/(app)/achievements/[id]', { id: current.resultId }))}
			{:else if current.resultId !== null && current.resultType === 'wishlist_item'}
				{@render resultLink(resolve('/(app)/vision/wishlist/[id]', { id: current.resultId }))}
			{/if}
		</p>
	{/if}
	{#if pending}
		<div
			class="mt-3 grid grid-cols-2 gap-2 md:flex"
			role="group"
			aria-label="{m.inbox_sort_as()}: {name}"
		>
			{#each Object.entries(types) as [type, label] (type)}
				{const active = $derived(sorting && draft.form.type === type)}
				<button
					type="button"
					class={[active ? 'button-solid' : 'button', 'min-h-11 px-3.5 text-[0.9375rem]']}
					aria-pressed={active}
					aria-disabled={action.pending}
					onclick={() => {
						if (!action.pending) choose(type as InboxResultType);
					}}
				>
					{label()}
				</button>
			{/each}
		</div>
		<form onsubmit={sort} class="mt-4" hidden={!sorting}>
			<fieldset disabled={action.pending} class="min-w-0 space-y-4">
				<div>
					<label for="{id}-title" class="mb-1.5 block text-sm font-semibold">
						{m.task_title()}
					</label>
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
					<label for="{id}-content" class="mb-1.5 block text-sm font-semibold">
						{m.inbox_content()}
					</label>
					<textarea
						id="{id}-content"
						class="field"
						rows="3"
						maxlength="10000"
						bind:value={draft.form.content}></textarea>
				</div>
			</fieldset>
			<button class="button-solid mt-3.5 max-md:w-full" aria-disabled={action.pending}>
				{action.pending ? m.saving() : m.inbox_save_as({ type: types[draft.form.type]() })}
			</button>
		</form>
	{/if}
	<ErrorNote error={action.error} />
</li>

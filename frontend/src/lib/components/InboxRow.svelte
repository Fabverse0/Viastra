<script lang="ts">
	import { resolve } from '$app/paths';
	import {
		patchInboxItem,
		processInboxItem,
		type InboxItem,
		type InboxResultType
	} from '#lib/api/inbox.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { formatMoment } from '#lib/dates.js';
	import { splitThought } from '#lib/inbox.js';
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
	let form = $state<{ type: InboxResultType; title: string; content: string }>();

	const details = $derived(
		[formatMoment(item.createdAt), sources[item.source]?.()].filter(
			(detail) => detail !== undefined
		)
	);

	function sort(event: SubmitEvent) {
		event.preventDefault();
		const sent = form;
		if (!sent) return;
		void action.run(() => processInboxItem(item.id, { ...sent, title: sent.title.trim() }));
	}
</script>

<li class="border-b py-3">
	<p class="wrap-anywhere whitespace-pre-wrap">{item.content}</p>
	<p class="text-sm text-muted-foreground">{details.join(' · ')}</p>
	{#if item.resultType !== null}
		<p class="mt-1">
			{m.inbox_became({ type: types[item.resultType]() })}
			{#if item.resultId !== null && item.resultType === 'task'}
				<a
					class="inline-flex min-h-11 items-center underline underline-offset-4"
					href={resolve('/(app)/tasks/[id]', { id: item.resultId })}
				>
					{m.inbox_open_result()}
				</a>
			{:else if item.resultId !== null && item.resultType === 'note'}
				<a
					class="inline-flex min-h-11 items-center underline underline-offset-4"
					href={resolve('/(app)/notes/[id]', { id: item.resultId })}
				>
					{m.inbox_open_result()}
				</a>
			{/if}
		</p>
	{/if}
	<div class="flex flex-wrap items-start gap-2">
		{#if item.archivedAt === null && item.processedAt === null}
			<details
				class="min-w-0 flex-1 open:basis-full"
				ontoggle={(event) => {
					if (event.currentTarget.open) form ??= { type: 'task', ...splitThought(item.content) };
				}}
			>
				<summary class="min-h-11 py-2">
					{m.inbox_sort()}<span class="sr-only">: {item.content.slice(0, 60)}</span>
				</summary>
				{#if form}
					<form onsubmit={sort} class="pb-3">
						<fieldset disabled={action.pending} class="min-w-0 space-y-4">
							<fieldset>
								<legend>{m.inbox_sort_as()}</legend>
								<div class="flex flex-wrap gap-x-6">
									{#each Object.entries(types) as [type, label] (type)}
										<label class="choice">
											<input type="radio" bind:group={form.type} value={type} />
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
									bind:value={form.title}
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
									bind:value={form.content}></textarea>
							</div>
							<button class="button">{action.pending ? m.saving() : m.save()}</button>
						</fieldset>
					</form>
				{/if}
			</details>
		{/if}
		<button
			type="button"
			class="button"
			disabled={action.pending}
			onclick={() =>
				void action.run(() => patchInboxItem(item.id, { archived: item.archivedAt === null }))}
		>
			{item.archivedAt === null ? m.archive() : m.restore()}<span class="sr-only">
				: {item.content.slice(0, 60)}
			</span>
		</button>
	</div>
	<ErrorNote error={action.error} />
</li>

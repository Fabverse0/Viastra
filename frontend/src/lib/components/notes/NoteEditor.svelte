<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { tick } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import { createNote, getNote, patchNote, type Note } from '#lib/api/notes.js';
	import type { LinkedItem } from '#lib/api/links.js';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import Markdown from '#lib/markdown/Markdown.svelte';
	import { changes, insertLink, type Fields } from '#lib/notes/form.js';
	import type { Found } from '#lib/notes/targets.js';
	import { m } from '#lib/paraglide/messages.js';
	import LinkResults from './LinkResults.svelte';

	let {
		note,
		accept,
		targets = []
	}: { note?: Note; accept?: (note: Note) => void; targets?: LinkedItem[] } = $props();
	const blank: Fields & { updatedAt?: string } = { title: '', body: '' };
	const draft = useDraft(
		() => note ?? blank,
		({ title, body }) => ({ title, body }),
		changes
	);
	const action = new Action();
	const wide = new MediaQuery('(min-width: 56rem)');
	let preview = $state(false);
	let picking = $state(false);
	let query = $state('');
	let inserted = $state.raw<Found[]>([]);
	let saved = $state(false);
	const editing = $derived(wide.current || !preview);
	const archived = $derived(!!note?.archivedAt);
	const tooLong = $derived(new TextEncoder().encode(draft.form.body).length > 200 * 1024);
	const blocked = $derived(action.pending || tooLong || !draft.changed || !draft.form.title.trim());
	guardUnsaved(() => draft.changed);
	const overwrites = $derived(!action.pending && !!note && draft.conflicts.length > 0);

	function bodyField() {
		return document.getElementById('note-body') as HTMLTextAreaElement | null;
	}
	async function pick(item: Found) {
		if (action.pending) return;
		const field = bodyField();
		if (!field) return;
		const { body, caret } = insertLink(
			draft.form.body,
			field.selectionStart,
			field.selectionEnd,
			item
		);
		inserted = [...inserted, item];
		draft.form.body = body;
		picking = false;
		query = '';
		await tick();
		field.focus();
		field.setSelectionRange(caret, caret);
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (blocked) return;
		saved = false;
		const form = event.currentTarget as HTMLFormElement;
		const current = note;
		let created: Note | undefined;
		saved = await draft.save(
			action,
			async (patch) => {
				if (current) {
					const result = await patchNote(current.id, {
						...patch,
						expectedUpdatedAt: draft.stored.updatedAt
					});
					accept?.(result);
					return result;
				}
				created = await createNote({ ...draft.form });
				return created;
			},
			current && { fresh: () => getNote(current.id) }
		);
		if (saved && created && form.isConnected) {
			await goto(resolve('/(app)/notes/[id]', { id: created.id }), { replace: true });
		}
	}

	async function toggleArchive() {
		if (!note || action.pending || draft.changed) return;
		const id = note.id;
		saved = false;
		await action.run(async () => {
			const result = await patchNote(id, {
				archived: !archived,
				expectedUpdatedAt: draft.stored.updatedAt
			});
			accept?.(result);
		});
	}
</script>

<svelte:head>
	<title>{note?.title ?? m.note_new()} | {m.app_name()}</title>
</svelte:head>

<form onsubmit={save}>
	<!-- The title is shown once: as the field, or as the heading of an archived note. -->
	<div class="mb-5 flex flex-wrap items-start gap-x-6 gap-y-3">
		<div class="min-w-0 flex-[1_1_18rem]">
			{#if !archived || draft.changed}
				<h1 class="sr-only">{note?.title ?? m.note_new()}</h1>
				<textarea
					id="note-title"
					class="field-sizing-content w-full resize-none border-b border-line bg-transparent py-1 text-page wrap-anywhere"
					rows="1"
					required
					maxlength="200"
					aria-label={m.note_title()}
					placeholder={m.note_title()}
					readonly={action.pending}
					bind:value={
						() => draft.form.title, (value) => (draft.form.title = value.replace(/[\r\n]+/g, ' '))
					}
					onkeydown={(event) => {
						if (event.key !== 'Enter') return;
						event.preventDefault();
						bodyField()?.focus();
					}}></textarea>
			{:else}
				<h1 class="text-page wrap-anywhere">{note?.title}</h1>
			{/if}
		</div>
		{#if note}
			<div class="flex flex-col items-start gap-1 md:items-end">
				<button
					type="button"
					class="button"
					aria-disabled={action.pending || draft.changed}
					aria-describedby={draft.changed ? 'note-archive-hint' : undefined}
					onclick={toggleArchive}
				>
					{archived ? m.note_restore() : m.note_archive()}
				</button>
				{#if draft.changed}
					<p id="note-archive-hint" class="text-sm text-ink-soft">{m.note_save_first()}</p>
				{/if}
			</div>
		{/if}
	</div>
	<div class="card mb-3.5">
		{#if archived}<p role="status" class="mb-3">{m.note_archived()}</p>{/if}
		{#if !archived || draft.changed}
			<div class="my-3 flex flex-wrap items-center justify-between gap-2">
				{#if !wide.current}
					<Tabs
						items={[
							{ value: 'edit', label: m.note_edit() },
							{ value: 'preview', label: m.note_preview() }
						]}
						value={preview ? 'preview' : 'edit'}
						label={m.note_mode()}
						size="small"
						onchange={(value) => (preview = value === 'preview')}
					/>
				{/if}
				{#if editing}
					<button
						type="button"
						class="button"
						aria-expanded={picking}
						aria-disabled={action.pending}
						onclick={() => {
							if (!action.pending) picking = !picking;
						}}
					>
						{m.note_insert()}
					</button>
				{/if}
			</div>
			{#if picking && editing}
				<div class="mb-3">
					<label class="text-sm font-semibold" for="link-search">{m.note_find()}</label>
					<input
						id="link-search"
						class="field"
						type="search"
						bind:value={query}
						onkeydown={(e) => {
							if (e.key === 'Enter') e.preventDefault();
						}}
					/>
					{#if query.trim()}
						{#key query.trim()}
							<LinkResults query={query.trim()} exclude={note?.id} onpick={pick} />
						{/key}
					{/if}
				</div>
			{/if}
			<div class="grid gap-6 min-[56rem]:grid-cols-2">
				<div hidden={!editing} class="min-w-0">
					<label class="text-sm font-semibold" for="note-body">{m.note_body()}</label>
					<textarea
						id="note-body"
						class="field mt-1 min-h-64 resize-y leading-relaxed"
						rows="12"
						readonly={action.pending}
						bind:value={draft.form.body}></textarea>
				</div>
				{#if wide.current || preview}
					<section class="min-w-0">
						<h2 class="mb-3 text-heading">{m.note_preview()}</h2>
						{#if draft.form.body}<Markdown
								source={draft.form.body}
								targets={[...inserted, ...targets]}
							/>
						{:else}<p class="text-ink-soft">{m.note_preview_empty()}</p>{/if}
					</section>
				{/if}
			</div>
			{#if tooLong}<p role="alert" class="text-late">{m.note_body_limit()}</p>{/if}
			<div role="status">
				{#if overwrites}<p class="mt-3 font-semibold">{m.note_changed_elsewhere()}</p>{/if}
			</div>
			{#if overwrites && note}
				<details class="mt-1">
					<summary class="min-h-11 py-2">{m.note_other_version()}</summary>
					<p class="font-semibold wrap-anywhere">{draft.other('title')}</p>
					<p class="wrap-anywhere whitespace-pre-wrap">{draft.other('body')}</p>
				</details>
			{/if}
			<div class="mt-4 flex flex-wrap items-center gap-3">
				<button class="button-solid" aria-disabled={!!blocked}>
					{action.pending ? m.saving() : m.note_save()}
				</button>
				<span role="status">{saved && !draft.changed ? m.saved() : ''}</span>
			</div>
		{:else}
			<Markdown source={note?.body ?? ''} {targets} />
		{/if}
		<ErrorNote error={action.error} />
	</div>
</form>

<script lang="ts">
	import { tick, untrack } from 'svelte';
	import { resolve } from '$app/paths';
	import type { LinkedItem } from '#lib/api/links.js';
	import {
		getReview,
		patchReview,
		type PatchReviewInput,
		type ReviewDetail
	} from '#lib/api/reviews.js';
	import DraftNotice from '#lib/components/DraftNotice.svelte';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import LinkResults from '#lib/components/notes/LinkResults.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { draftStore } from '#lib/data/kept-drafts.js';
	import { rememberFocus } from '#lib/data/focus.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatMoment } from '#lib/dates.js';
	import Markdown from '#lib/markdown/Markdown.svelte';
	import { insertLink } from '#lib/notes/form.js';
	import type { Found } from '#lib/notes/targets.js';
	import { m } from '#lib/paraglide/messages.js';
	import {
		MAX_CONTENT_BYTES,
		MAX_FOCUS,
		oneLine,
		reviewChanges,
		reviewForm,
		type ReviewForm
	} from '#lib/reviews/form.js';
	import { periodLabels } from '#lib/reviews/labels.js';
	import { nearness, periodTitle, stepPeriod } from '#lib/reviews/period.js';

	let {
		review,
		userId,
		today,
		targets = [],
		accept
	}: {
		review: ReviewDetail;
		userId: string;
		today: string;
		/** What the stored text links to, with the current titles. */
		targets?: LinkedItem[];
		/** Shows an answer of the server right away. */
		accept: (review: ReviewDetail) => void;
	} = $props();

	const id = $props.id();
	const { kind, periodStart } = untrack(() => review);
	const labels = periodLabels[kind];
	const action = new Action();
	const draft = useDraft(
		() => review,
		reviewForm,
		reviewChanges,
		untrack(() => draftStore(userId, `review.${kind}.${periodStart}`))
	);
	guardUnsaved(() => draft.changed);

	let saved = $state(false);
	let preview = $state(false);
	let picking = $state(false);
	let query = $state('');
	let inserted = $state.raw<Found[]>([]);
	let field = $state<HTMLTextAreaElement>();
	const startsEmpty = untrack(() => !draft.form.content.trim());

	const next = stepPeriod(kind, periodStart, 1).from;
	const near = $derived(nearness(kind, periodStart, today));
	const nextTitle = $derived(periodTitle(kind, next, today));
	const focusLabel = $derived(
		near === 'current'
			? labels.nextFocus()
			: near === 'previous'
				? labels.focus()
				: m.review_next_after({ period: nextTitle })
	);
	const focusHint = $derived.by(() => {
		if (near !== 'current' && near !== 'previous') return undefined;
		const shown = kind === 'weekly' ? m.review_next_today : m.review_next_reviews;
		return shown({ period: nextTitle });
	});
	const tooLong = $derived(new TextEncoder().encode(draft.form.content).length > MAX_CONTENT_BYTES);
	const blocked = $derived(action.pending || tooLong);
	/** A finished review is for reading, unless there is text in it that is not saved. */
	const reading = $derived(review.completedAt !== null && !draft.changed);

	async function send(changes: PatchReviewInput) {
		const answer = await patchReview(kind, periodStart, changes);
		accept(answer);
		return answer;
	}
	const fresh = () => getReview(kind, periodStart);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (blocked || !draft.changed) return;
		saved = false;
		await draft.save(action, send, { fresh, saved: () => (saved = true) });
	}

	async function finish() {
		if (blocked) return;
		saved = false;
		// The button goes away at once, and the rest of the page takes a while to load again.
		const restoreFocus = rememberFocus();
		const focusNext = () => void restoreFocus();
		if (draft.changed) {
			const done = (changes: PatchReviewInput) => send({ ...changes, completed: true });
			const sent = await draft.save(action, done, { fresh, saved: focusNext });
			// Nothing was sent when the other device turned out to have the same text.
			if (!sent || draft.stored.completedAt) return;
		}
		await action.run(() => send({ completed: true }), focusNext);
	}

	function reopen() {
		saved = false;
		preview = false;
		const restoreFocus = rememberFocus();
		void action.run(
			() => send({ completed: false }),
			() => void restoreFocus()
		);
	}

	async function pick(item: Found) {
		if (!field || action.pending) return;
		const { selectionStart, selectionEnd } = field;
		const { body, caret } = insertLink(draft.form.content, selectionStart, selectionEnd, item);
		inserted = [...inserted, item];
		draft.form.content = body;
		picking = false;
		query = '';
		await tick();
		field.focus();
		field.setSelectionRange(caret, caret);
	}

	const fieldLabels: Record<keyof ReviewForm, () => string> = {
		content: m.review_content,
		nextFocus: () => focusLabel
	};
</script>

<section class="card bg-paper-strong!" id="writing" tabindex="-1">
	<h2 class="text-heading">{m.review_writing()}</h2>
	{#if reading}
		<p class="mt-1 text-caption text-muted-foreground">
			{m.review_done_on({ moment: formatMoment(review.completedAt ?? '') })}
		</p>
		<div class="mt-4 max-w-prose">
			{#if review.content.trim()}
				<Markdown source={review.content} targets={[...inserted, ...targets]} />
			{:else}
				<p class="text-muted-foreground">{m.review_content_empty()}</p>
			{/if}
		</div>
		{#if review.nextFocus}
			<h3 class="mt-5 text-caption text-muted-foreground">{focusLabel}</h3>
			<p class="mt-0.5 text-task wrap-anywhere">{review.nextFocus}</p>
			{#if focusHint}<p class="mt-0.5 text-caption text-muted-foreground">{focusHint}</p>{/if}
		{/if}
		<button type="button" class="button mt-5" aria-disabled={action.pending} onclick={reopen}>
			{m.review_reopen()}
		</button>
	{:else}
		<form onsubmit={save}>
			<details class="mt-2" open={startsEmpty}>
				<summary class="min-h-11 py-3 text-caption font-semibold">{m.review_prompts()}</summary>
				<ul class="list-disc pl-5 text-muted-foreground">
					{#each labels.prompts as prompt (prompt)}<li class="py-0.5">{prompt()}</li>{/each}
				</ul>
				{#if kind === 'monthly'}
					<a class="button-quiet -ml-3" href={resolve('/(app)/achievements')}>
						{m.review_open_achievements()}
					</a>
				{/if}
			</details>
			<div class="mt-3 mb-3 flex flex-wrap items-center justify-between gap-2">
				<Tabs
					items={[
						{ value: 'edit', label: m.note_edit() },
						{ value: 'preview', label: m.note_preview() }
					]}
					value={preview ? 'preview' : 'edit'}
					label={m.review_mode()}
					size="small"
					onchange={(value) => (preview = value === 'preview')}
				/>
				{#if !preview}
					<button
						type="button"
						class="button"
						aria-expanded={picking}
						onclick={() => (picking = !picking)}
					>
						{m.note_insert()}
					</button>
				{/if}
			</div>
			{#if picking && !preview}
				<div class="mb-3">
					<label class="text-sm font-semibold" for="{id}-search">{m.note_find()}</label>
					<input
						id="{id}-search"
						class="field mt-1"
						type="search"
						bind:value={query}
						onkeydown={(event) => {
							if (event.key === 'Enter') event.preventDefault();
						}}
					/>
					{#if query.trim()}
						{#key query.trim()}<LinkResults query={query.trim()} onpick={pick} />{/key}
					{/if}
				</div>
			{/if}
			<div hidden={preview}>
				<label class="text-sm font-semibold" for="{id}-content">{m.review_content()}</label>
				<textarea
					id="{id}-content"
					class="field content mt-1"
					rows="10"
					aria-invalid={tooLong}
					bind:this={field}
					bind:value={draft.form.content}></textarea>
			</div>
			{#if preview}
				<div class="min-h-60 max-w-prose">
					{#if draft.form.content.trim()}
						<Markdown source={draft.form.content} targets={[...inserted, ...targets]} />
					{:else}
						<p class="text-muted-foreground">{m.note_preview_empty()}</p>
					{/if}
				</div>
			{/if}
			{#if tooLong}<p role="alert" class="mt-2 text-late">{m.review_content_limit()}</p>{/if}

			<label class="mt-5 block text-sm font-semibold" for="{id}-focus">{focusLabel}</label>
			<textarea
				id="{id}-focus"
				class="field focus mt-1"
				rows="1"
				maxlength={MAX_FOCUS}
				enterkeyhint="done"
				aria-describedby={focusHint ? `${id}-focus-hint` : undefined}
				bind:value={() => draft.form.nextFocus, (value) => (draft.form.nextFocus = oneLine(value))}
				onkeydown={(event) => {
					if (event.key === 'Enter') event.preventDefault();
				}}></textarea>
			{#if focusHint}
				<p id="{id}-focus-hint" class="mt-1 text-caption text-muted-foreground">{focusHint}</p>
			{/if}

			<DraftNotice {draft} labels={fieldLabels} describe={(_, value) => String(value)} />
			<div class="mt-5 flex flex-wrap items-center gap-2.5">
				<button
					type="button"
					class="button-solid max-md:flex-auto"
					aria-disabled={blocked}
					onclick={finish}
				>
					{draft.changed ? m.review_save_finish() : m.review_finish()}
				</button>
				<button class="button max-md:flex-auto" aria-disabled={blocked || !draft.changed}>
					{action.pending
						? m.saving()
						: draft.conflicts.length > 0
							? m.draft_save_mine()
							: m.review_save()}
				</button>
			</div>
			<p role="status" class="mt-2 text-caption text-muted-foreground">
				{saved && !draft.changed ? m.saved() : ''}
			</p>
		</form>
	{/if}
	<ErrorNote error={action.error} />
</section>

<style>
	/* Grows with what is written, so that a phone never scrolls inside a small box. */
	textarea {
		field-sizing: content;
		line-height: 1.6;
	}
	.content {
		min-height: 15rem;
	}
	.focus {
		min-height: 3rem;
		resize: none;
	}
</style>

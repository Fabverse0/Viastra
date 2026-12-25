<script lang="ts">
	import { untrack } from 'svelte';
	import { patchDailyLog, type DailyLog, type Mood } from '#lib/api/dailylog.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { draftStore } from '#lib/data/kept-drafts.js';
	import { logChanges, logForm, type LogForm } from '#lib/data/log-form.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { moods } from '#lib/moods.js';
	import { m } from '#lib/paraglide/messages.js';
	import DraftNotice from './DraftNotice.svelte';
	import ErrorNote from './ErrorNote.svelte';
	import MoodPicker from './MoodPicker.svelte';

	let { log, userId }: { log: DailyLog; userId: string } = $props();

	const id = $props.id();
	const action = new Action();
	const draft = useDraft(
		() => log,
		logForm,
		logChanges,
		untrack(() => draftStore(userId, `log.${log.date}`))
	);
	let saved = $state(false);
	guardUnsaved(() => draft.changed);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!draft.changed || action.pending) return;
		saved = false;
		const { date } = log;
		await draft.save(
			action,
			(changes) => patchDailyLog(date, { ...changes, expectedUpdatedAt: draft.stored.updatedAt }),
			{
				saved: () => (saved = true)
			}
		);
	}

	const labels: Record<keyof LogForm, () => string> = {
		mood: m.today_mood,
		note: m.log_note,
		gratitude: m.log_gratitude,
		tags: m.log_tags
	};
	function describe(field: keyof LogForm, value: LogForm[keyof LogForm]): string {
		if (field !== 'mood') return String(value);
		return moods.find((mood) => mood.value === value)?.label() ?? '';
	}
</script>

<form onsubmit={save} class="card bg-paper-strong!">
	<h2 class="mb-3 text-heading">{m.today_mood()}</h2>
	<MoodPicker
		value={draft.form.mood}
		label={m.today_mood()}
		onchoose={(mood: Mood | null) => (draft.form.mood = mood)}
	/>
	<label for="{id}-note">{m.log_note()}</label>
	<textarea
		id="{id}-note"
		class="field note"
		rows="8"
		maxlength="20000"
		bind:value={draft.form.note}></textarea>
	<label for="{id}-gratitude">{m.log_gratitude()}</label>
	<textarea
		id="{id}-gratitude"
		class="field"
		rows="3"
		maxlength="5000"
		bind:value={draft.form.gratitude}></textarea>
	<label for="{id}-tags">{m.log_tags()}</label>
	<input id="{id}-tags" class="field" autocomplete="off" bind:value={draft.form.tags} />
	<DraftNotice {draft} {labels} {describe} />
	<div class="mt-5 flex flex-wrap items-center gap-3">
		<button class="button-solid max-md:flex-1" aria-disabled={action.pending || !draft.changed}>
			{action.pending ? m.saving() : draft.conflicts.length > 0 ? m.draft_save_mine() : m.save()}
		</button>
		<p role="status" class="text-caption text-muted-foreground">
			{saved && !draft.changed ? m.saved() : ''}
		</p>
	</div>
	<ErrorNote error={action.error} />
</form>

<style>
	label {
		display: block;
		margin: 1.125rem 0 0.25rem;
		font-size: 0.875rem;
		font-weight: 600;
	}
	/* Grows with what is written, so that a phone never scrolls inside a small box. */
	textarea {
		field-sizing: content;
		min-height: 6rem;
		line-height: 1.6;
	}
	.note {
		min-height: 15rem;
	}
</style>

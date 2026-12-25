<script lang="ts">
	import { patchDailyLog, type DailyLog, type Mood } from '#lib/api/dailylog.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { logChanges, logForm } from '#lib/data/log-form.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';
	import MoodPicker from './MoodPicker.svelte';

	let { log }: { log: DailyLog } = $props();

	const id = $props.id();
	const action = new Action();
	const draft = useDraft(() => log, logForm, logChanges);
	let saved = $state(false);
	guardUnsaved(() => draft.changed);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!draft.changed || action.pending) return;
		saved = false;
		saved = await draft.save(action, (changes) => patchDailyLog(log.date, changes));
	}
</script>

<form onsubmit={save} class="mt-4 space-y-4">
	<div>
		<p>{m.mood_heading()}</p>
		<MoodPicker
			value={draft.form.mood}
			label={m.mood_heading()}
			onchoose={(mood: Mood | null) => (draft.form.mood = mood)}
		/>
	</div>
	<div>
		<label for="{id}-tags">{m.log_tags()}</label>
		<input id="{id}-tags" class="field" autocomplete="off" bind:value={draft.form.tags} />
	</div>
	<div>
		<label for="{id}-note">{m.log_note()}</label>
		<textarea id="{id}-note" class="field" rows="8" maxlength="20000" bind:value={draft.form.note}
		></textarea>
	</div>
	<div>
		<label for="{id}-gratitude">{m.log_gratitude()}</label>
		<textarea
			id="{id}-gratitude"
			class="field"
			rows="3"
			maxlength="5000"
			bind:value={draft.form.gratitude}></textarea>
	</div>
	<button class="button" aria-disabled={action.pending || !draft.changed}>
		{action.pending ? m.saving() : m.save()}
	</button>
	<p role="status">{saved && !draft.changed ? m.saved() : ''}</p>
	<ErrorNote error={action.error} />
</form>

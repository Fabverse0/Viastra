<script lang="ts">
	import { patchDailyLog, type DailyLog, type Mood } from '#lib/api/dailylog.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { parseTags } from '#lib/tags.js';
	import ErrorNote from './ErrorNote.svelte';
	import MoodPicker from './MoodPicker.svelte';

	let { log }: { log: DailyLog } = $props();

	type Draft = { mood?: Mood | null; tags?: string; note?: string; gratitude?: string };

	const id = $props.id();
	const action = new Action();
	// Only the fields that were touched. The others keep following the server.
	let draft = $state.raw<Draft>({});
	let saved = $state(false);

	const values = $derived({
		mood: log.mood,
		tags: log.moodTags.join(', '),
		note: log.note,
		gratitude: log.gratitude,
		...draft
	});
	const changed = $derived(Object.keys(draft).length > 0);
	guardUnsaved(() => changed);

	function edit(change: Draft) {
		draft = { ...draft, ...change };
		saved = false;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		const sent = draft;
		const { tags, ...fields } = sent;
		saved = await action.run(() =>
			patchDailyLog(log.date, {
				...fields,
				...(tags !== undefined && { moodTags: parseTags(tags) })
			})
		);
		if (!saved) return;
		// Keeps what was typed while saving.
		draft = Object.fromEntries(
			Object.entries(draft).filter(([field, value]) => sent[field as keyof Draft] !== value)
		);
	}
</script>

<form onsubmit={save} class="mt-4 space-y-4">
	<div>
		<p>{m.mood_heading()}</p>
		<MoodPicker
			value={values.mood}
			label={m.mood_heading()}
			onchoose={(mood: Mood | null) => edit({ mood })}
		/>
	</div>
	<div>
		<label for="{id}-tags">{m.log_tags()}</label>
		<input
			id="{id}-tags"
			class="field"
			autocomplete="off"
			bind:value={() => values.tags, (tags) => edit({ tags })}
		/>
	</div>
	<div>
		<label for="{id}-note">{m.log_note()}</label>
		<textarea
			id="{id}-note"
			class="field"
			rows="8"
			maxlength="20000"
			bind:value={() => values.note, (note) => edit({ note })}></textarea>
	</div>
	<div>
		<label for="{id}-gratitude">{m.log_gratitude()}</label>
		<textarea
			id="{id}-gratitude"
			class="field"
			rows="3"
			maxlength="5000"
			bind:value={() => values.gratitude, (gratitude) => edit({ gratitude })}></textarea>
	</div>
	<button class="button" disabled={action.pending || !changed}>
		{action.pending ? m.saving() : m.save()}
	</button>
	<p role="status">{saved && !changed ? m.saved() : ''}</p>
	<ErrorNote error={action.error} />
</form>

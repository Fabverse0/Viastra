<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import { patchGoal, type Goal } from '#lib/api/goals.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { goalChanges, goalForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';
	import GoalFields from './GoalFields.svelte';

	let { goal, areas }: { goal: Goal; areas: Area[] } = $props();

	const action = new Action();
	const draft = useDraft(() => goal, goalForm, goalChanges);
	let saved = $state(false);
	guardUnsaved(() => draft.changed);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		saved = false;
		saved = await draft.save(action, (changes) => patchGoal(goal.id, changes));
	}
</script>

<form onsubmit={save}>
	<fieldset disabled={action.pending} class="min-w-0">
		<GoalFields bind:form={draft.form} {areas} />
		<button class="button mt-4" disabled={!draft.changed}>
			{action.pending ? m.saving() : m.save()}
		</button>
	</fieldset>
	<p role="status" class="mt-2">{saved && !draft.changed ? m.saved() : ''}</p>
</form>
<ErrorNote error={action.error} />

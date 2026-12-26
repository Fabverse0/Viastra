<script lang="ts">
	import { untrack } from 'svelte';
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import { createAchievement } from '#lib/api/achievements.js';
	import type { Area } from '#lib/api/areas.js';
	import {
		achievementChanges,
		achievementForm,
		blankAchievement,
		newAchievement,
		type AchievementForm
	} from '#lib/achievements/form.js';
	import { fieldLabels } from '#lib/achievements/labels.js';
	import DraftNotice from '#lib/components/DraftNotice.svelte';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { draftStore } from '#lib/data/kept-drafts.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { choosableAreas } from '#lib/goals/areas.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import AchievementFields from './AchievementFields.svelte';

	let {
		open = $bindable(false),
		areas,
		today,
		userId
	}: { open?: boolean; areas: Area[]; today: string; userId: string } = $props();

	const action = new Action();
	const blank = $derived(blankAchievement(today));
	// Outside the dialog, so that closing it does not lose what was typed.
	const draft = useDraft(
		() => blank,
		achievementForm,
		achievementChanges,
		untrack(() => draftStore(userId, 'achievement.new'))
	);
	guardUnsaved(() => draft.changed);

	async function create(event: SubmitEvent) {
		event.preventDefault();
		const sent = newAchievement(blank, draft.form);
		await action.run(
			() => createAchievement(sent),
			({ title }) => {
				draft.discard();
				open = false;
				toast.show({ text: m.achievement_created({ title }) });
			}
		);
	}
	/** Nothing is stored yet, so a new day is not a change from another device. */
	const notice = {
		get restored() {
			return draft.restored;
		},
		get changed() {
			return draft.changed;
		},
		conflicts: [],
		other: <Field extends keyof AchievementForm>(field: Field) => draft.other(field),
		takeOther: () => {},
		discard: () => draft.discard()
	};
</script>

<button type="button" class="button-solid" onclick={() => (open = true)}>
	<PlusIcon weight="bold" size="1.125rem" aria-hidden="true" />
	{draft.changed ? m.achievement_resume_new() : m.achievement_add()}
</button>
<Dialog bind:open title={m.achievement_add()}>
	<form onsubmit={create}>
		<fieldset disabled={action.pending} class="min-w-0" data-autofocus>
			<AchievementFields
				bind:form={draft.form}
				areas={choosableAreas(areas, draft.form.areaId)}
				lastDay={today}
			/>
		</fieldset>
		<DraftNotice draft={notice} labels={fieldLabels} describe={(_field, value) => String(value)} />
		<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
			{action.pending ? m.saving() : m.achievement_add()}
		</button>
		<ErrorNote error={action.error} />
	</form>
</Dialog>

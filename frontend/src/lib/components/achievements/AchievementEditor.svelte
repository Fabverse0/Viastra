<script lang="ts">
	import { untrack } from 'svelte';
	import PencilSimpleIcon from 'phosphor-svelte/lib/PencilSimpleIcon';
	import {
		getAchievement,
		patchAchievement,
		type Achievement,
		type PatchAchievementInput
	} from '#lib/api/achievements.js';
	import type { Area } from '#lib/api/areas.js';
	import {
		achievementChanges,
		achievementForm,
		type AchievementForm
	} from '#lib/achievements/form.js';
	import { fieldLabels } from '#lib/achievements/labels.js';
	import DraftNotice from '#lib/components/DraftNotice.svelte';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { draftStore } from '#lib/data/kept-drafts.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatDate } from '#lib/dates.js';
	import { choosableAreas } from '#lib/goals/areas.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import AchievementFields from './AchievementFields.svelte';

	let {
		achievement,
		areas,
		today,
		userId,
		open = $bindable(false),
		send
	}: {
		achievement: Achievement;
		areas: Area[];
		today: string;
		userId: string;
		open?: boolean;
		/** Saves changes, and shows the answer. */
		send: (changes: PatchAchievementInput) => Promise<Achievement>;
	} = $props();

	const action = new Action();
	// Outside the dialog, so that closing it does not lose what was typed.
	const draft = useDraft(
		() => achievement,
		achievementForm,
		achievementChanges,
		untrack(() => draftStore(userId, `achievement.${achievement.id}`))
	);
	guardUnsaved(() => draft.changed);
	// A stored date can be ahead of today after a move to an earlier time zone.
	const lastDay = $derived(achievement.date > today ? achievement.date : today);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!draft.changed || action.pending) return;
		const { id } = achievement;
		await draft.save(action, send, {
			fresh: () => getAchievement(id),
			saved: () => {
				if (draft.changed) return;
				open = false;
				toast.show({ text: m.saved() });
			}
		});
	}

	async function archive() {
		const { id, title } = achievement;
		await action.run(
			() => send({ archived: true }),
			() => {
				open = false;
				toast.show({
					text: m.goal_put_away({ title }),
					undo: async () => {
						await patchAchievement(id, { archived: false });
						await refreshAll();
					}
				});
			}
		);
	}

	function describe(field: keyof AchievementForm, value: string): string {
		if (field === 'date') return formatDate(value);
		if (field !== 'areaId') return value;
		const area = areas.find(({ id }) => id === value);
		return area ? areaLabel(area) : m.ui_no_area();
	}
</script>

<button type="button" class="button" onclick={() => (open = true)}>
	<PencilSimpleIcon weight="bold" size="1.25rem" aria-hidden="true" />
	{draft.changed ? m.achievement_resume_edit() : m.achievement_edit()}
</button>
<Dialog bind:open title={m.achievement_edit()}>
	<form onsubmit={save}>
		<fieldset disabled={action.pending} class="min-w-0">
			<AchievementFields
				bind:form={draft.form}
				areas={choosableAreas(areas, achievement.areaId ?? '')}
				{lastDay}
			/>
		</fieldset>
		<DraftNotice {draft} labels={fieldLabels} {describe} />
		<button class="button-solid mt-5 w-full" aria-disabled={action.pending || !draft.changed}>
			{action.pending ? m.saving() : draft.conflicts.length > 0 ? m.draft_save_mine() : m.save()}
		</button>
	</form>
	<ErrorNote error={action.error} />
	{#if achievement.archivedAt === null}
		<div class="mt-5 border-t border-hairline pt-5">
			<button
				type="button"
				class="button"
				aria-disabled={action.pending}
				onclick={() => void archive()}
			>
				{m.archive()}
			</button>
		</div>
	{/if}
</Dialog>

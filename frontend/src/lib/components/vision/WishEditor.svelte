<script lang="ts">
	import PencilSimpleIcon from 'phosphor-svelte/lib/PencilSimpleIcon';
	import type { Goal } from '#lib/api/goals.js';
	import { getWish, patchWish, type Wish } from '#lib/api/manifesting.js';
	import DraftNotice from '#lib/components/DraftNotice.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { rememberFocus } from '#lib/data/focus.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import { goalName } from '#lib/vision/describe.js';
	import { wishChanges, wishForm, type WishForm } from '#lib/vision/form.js';
	import { archiveWish } from '#lib/vision/change.js';
	import { rewardChoices } from '#lib/vision/wish.js';
	import VisionError from './VisionError.svelte';
	import WishFields from './WishFields.svelte';

	let {
		wish,
		goals,
		open = $bindable(false),
		accept
	}: {
		wish: Wish;
		goals: Goal[];
		open?: boolean;
		/** Shows the answer to a change. */
		accept: (wish: Wish) => void;
	} = $props();

	const labels: Record<keyof WishForm, () => string> = {
		title: m.task_title,
		price: m.wish_price,
		url: m.wish_link,
		rewardGoalId: m.wish_reward,
		description: m.vision_description_heading
	};

	const action = new Action();
	let editButton = $state<HTMLButtonElement>();
	// Outside the dialog, so that closing it does not lose what was typed.
	const draft = useDraft(() => wish, wishForm, wishChanges);
	guardUnsaved(() => draft.changed);

	function describe(field: keyof WishForm, value: string): string {
		if (field !== 'rewardGoalId') return value;
		const goal = rewardChoices(goals, draft.stored.rewardGoal).find(({ id }) => id === value);
		return goal ? goalName(goal) : m.wish_reward_none();
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!draft.changed) return;
		const { id } = wish;
		const saved = await draft.save(
			action,
			async (changes) => {
				const answer = await patchWish(id, changes);
				accept(answer);
				return answer;
			},
			{ fresh: () => getWish(id) }
		);
		if (!saved) return;
		// The button that opened this may be gone, now that the wish has details.
		const restoreFocus = rememberFocus(() => editButton);
		open = false;
		await restoreFocus();
		toast.show({ text: m.saved() });
	}

	async function archive() {
		if (draft.changed && !confirm(m.goal_archive_unsaved())) return;
		if (!(await archiveWish(action, wish, accept))) return;
		draft.discard();
		open = false;
	}
</script>

<button bind:this={editButton} type="button" class="button" onclick={() => (open = true)}>
	<PencilSimpleIcon weight="bold" size="1.25rem" aria-hidden="true" />
	{m.wish_edit()}
</button>
<Dialog bind:open title={m.wish_edit()}>
	<form onsubmit={save}>
		<fieldset disabled={action.pending} class="min-w-0">
			<!-- A wish that came true cannot wait for another goal. -->
			<WishFields
				bind:form={draft.form}
				goals={wish.fulfilledAt === null ? goals : []}
				linked={draft.stored.rewardGoal}
			/>
		</fieldset>
		<DraftNotice {draft} {labels} {describe} />
		<div class="mt-5 flex flex-wrap gap-2">
			<button class="button-solid flex-1" aria-disabled={action.pending || !draft.changed}>
				{action.pending ? m.saving() : m.save()}
			</button>
			{#if wish.archivedAt === null}
				<button type="button" class="button" aria-disabled={action.pending} onclick={archive}>
					{m.archive()}
				</button>
			{/if}
		</div>
	</form>
	<VisionError error={action.error} />
</Dialog>

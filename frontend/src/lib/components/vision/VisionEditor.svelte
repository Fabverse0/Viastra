<script lang="ts">
	import PencilSimpleIcon from 'phosphor-svelte/lib/PencilSimpleIcon';
	import type { Area } from '#lib/api/areas.js';
	import { getVisionItem, patchVisionItem, type VisionItem } from '#lib/api/manifesting.js';
	import DraftNotice from '#lib/components/DraftNotice.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { choosableAreas } from '#lib/goals/areas.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import { visionChanges, visionForm, type VisionForm } from '#lib/vision/form.js';
	import VisionError from './VisionError.svelte';
	import VisionFields from './VisionFields.svelte';

	let {
		item,
		areas,
		accept
	}: {
		item: VisionItem;
		areas: Area[];
		/** Shows the answer to a change. */
		accept: (item: VisionItem) => void;
	} = $props();

	const labels: Record<keyof VisionForm, () => string> = {
		title: m.task_title,
		imageUrl: m.vision_picture,
		areaId: m.task_area,
		description: m.vision_description_heading
	};

	const action = new Action();
	let open = $state(false);
	// Outside the dialog, so that closing it does not lose what was typed.
	const draft = useDraft(() => item, visionForm, visionChanges);
	guardUnsaved(() => draft.changed);

	function describe(field: keyof VisionForm, value: string): string {
		if (field !== 'areaId') return value;
		const area = areas.find(({ id }) => id === value);
		return area ? areaLabel(area) : m.ui_no_area();
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!draft.changed) return;
		const { id } = item;
		const saved = await draft.save(
			action,
			async (changes) => {
				const answer = await patchVisionItem(id, changes);
				accept(answer);
				return answer;
			},
			{ fresh: () => getVisionItem(id) }
		);
		if (!saved) return;
		open = false;
		toast.show({ text: m.saved() });
	}

	async function archive() {
		if (draft.changed && !confirm(m.goal_archive_unsaved())) return;
		const { id, title } = item;
		const done = await action.run(async () =>
			accept(await patchVisionItem(id, { archived: true }))
		);
		if (!done) return;
		open = false;
		toast.show({
			text: m.vision_put_away({ title }),
			undo: async () => {
				await patchVisionItem(id, { archived: false });
				await refreshAll();
			}
		});
	}
</script>

<button type="button" class="button" onclick={() => (open = true)}>
	<PencilSimpleIcon weight="bold" size="1.25rem" aria-hidden="true" />
	{m.vision_edit()}
</button>
<Dialog bind:open title={m.vision_edit()}>
	<form onsubmit={save}>
		<fieldset disabled={action.pending} class="min-w-0">
			<VisionFields
				bind:form={draft.form}
				areas={choosableAreas(areas, draft.stored.areaId ?? '')}
			/>
		</fieldset>
		<DraftNotice {draft} {labels} {describe} />
		<div class="mt-5 flex flex-wrap gap-2">
			<button class="button-solid flex-1" aria-disabled={action.pending || !draft.changed}>
				{action.pending ? m.saving() : m.save()}
			</button>
			{#if item.archivedAt === null}
				<button type="button" class="button" aria-disabled={action.pending} onclick={archive}>
					{m.archive()}
				</button>
			{/if}
		</div>
	</form>
	<VisionError error={action.error} />
</Dialog>

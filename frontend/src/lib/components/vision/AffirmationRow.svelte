<script lang="ts">
	import { untrack } from 'svelte';
	import ArchiveIcon from 'phosphor-svelte/lib/ArchiveIcon';
	import PencilSimpleIcon from 'phosphor-svelte/lib/PencilSimpleIcon';
	import { getAffirmation, patchAffirmation, type Affirmation } from '#lib/api/manifesting.js';
	import DraftNotice from '#lib/components/DraftNotice.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { keepWhile } from '#lib/data/kept.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import { affirmationChanges, affirmationForm } from '#lib/vision/form.js';
	import AffirmationField from './AffirmationField.svelte';
	import VisionError from './VisionError.svelte';

	let {
		affirmation,
		today,
		accept
	}: {
		affirmation: Affirmation;
		/** Whether it is the one of today. */
		today: boolean;
		/** Shows the answer to a change. */
		accept: (affirmation: Affirmation) => void;
	} = $props();

	const action = new Action();
	let open = $state(false);
	let discarded = $state(false);
	// Outside the dialog, so that closing it does not lose what was typed.
	const draft = useDraft(() => affirmation, affirmationForm, affirmationChanges);
	guardUnsaved(() => draft.changed);
	keepWhile(
		untrack(() => affirmation.id),
		() => draft.changed && !discarded
	);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!draft.changed) return;
		const { id } = affirmation;
		const saved = await draft.save(
			action,
			async (changes) => {
				const answer = await patchAffirmation(id, changes);
				accept(answer);
				return answer;
			},
			{ fresh: () => getAffirmation(id) }
		);
		if (saved) open = false;
	}

	async function archive() {
		if (draft.changed && !confirm(m.goal_archive_unsaved())) return;
		const { id } = affirmation;
		discarded = true;
		if (!(await action.run(async () => accept(await patchAffirmation(id, { archived: true }))))) {
			discarded = false;
			return;
		}
		toast.show({
			text: m.affirmation_put_away(),
			undo: async () => {
				await patchAffirmation(id, { archived: false });
				await refreshAll();
			}
		});
	}
</script>

<li class="border-b border-hairline py-2 last:border-0">
	<div class="flex items-center gap-2">
		<div class="min-w-0 flex-1 py-1">
			<p class="text-task wrap-anywhere whitespace-pre-line">{affirmation.content}</p>
			{#if today}<p class="chip mt-1">{m.affirmation_is_today()}</p>{/if}
		</div>
		<button
			type="button"
			class="icon-button"
			aria-label="{m.edit()}: {affirmation.content}"
			onclick={() => (open = true)}
		>
			<PencilSimpleIcon weight="bold" size="1.25rem" aria-hidden="true" />
		</button>
		<button
			type="button"
			class="icon-button"
			aria-label="{m.archive()}: {affirmation.content}"
			aria-disabled={action.pending}
			onclick={archive}
		>
			<ArchiveIcon weight="bold" size="1.25rem" aria-hidden="true" />
		</button>
	</div>
	{#if !open}<VisionError error={action.error} />{/if}
	<Dialog bind:open title={m.affirmation_edit()}>
		<form onsubmit={save}>
			<fieldset disabled={action.pending} class="min-w-0" data-autofocus>
				<AffirmationField bind:form={draft.form} />
			</fieldset>
			<DraftNotice
				{draft}
				labels={{ content: m.affirmation_content }}
				describe={(_, value) => String(value)}
			/>
			<button class="button-solid mt-5 w-full" aria-disabled={action.pending || !draft.changed}>
				{action.pending ? m.saving() : m.save()}
			</button>
		</form>
		<VisionError error={action.error} />
	</Dialog>
</li>

<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import type { Area } from '#lib/api/areas.js';
	import { promoteWish, type Wish } from '#lib/api/manifesting.js';
	import GoalFields from '#lib/components/GoalFields.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { choosableAreas } from '#lib/goals/areas.js';
	import { newGoal, type GoalForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import { isTouched } from '#lib/vision/form.js';
	import { promoteForm } from '#lib/vision/wish.js';
	import VisionError from './VisionError.svelte';

	let {
		wish,
		areas,
		today,
		accept
	}: {
		wish: Wish;
		areas: Area[];
		today: string;
		/** Shows the answer to a change. */
		accept: (wish: Wish) => void;
	} = $props();

	const action = new Action();
	let open = $state(false);
	let element = $state<HTMLFormElement>();
	/** What the wish said when the form was filled. */
	let start = $state.raw<GoalForm>();
	// Outside the dialog, so that closing it does not lose what was typed.
	let form = $state<GoalForm>();
	const touched = $derived(!!form && !!start && isTouched(form, start));
	guardUnsaved(() => touched);

	function show() {
		if (!touched) {
			start = promoteForm(wish, today);
			form = { ...start };
		}
		open = true;
	}

	async function promote(event: SubmitEvent) {
		event.preventDefault();
		const sent = form;
		const { id } = wish;
		if (!sent) return;
		await action.run(
			() => promoteWish(id, newGoal(sent)),
			(answer) => {
				// Someone who closed the dialog meanwhile stays where they are.
				const waiting = element?.isConnected;
				form = undefined;
				open = false;
				accept(answer);
				const goal = answer.promotedGoal;
				if (!goal) return;
				toast.show({ text: m.goal_created({ title: goal.title }) });
				if (waiting) void goto(resolve('/(app)/goals/[id]', { id: goal.id }));
			}
		);
	}
</script>

<button type="button" class="button" onclick={show}>{m.wish_promote()}</button>
<Dialog bind:open title={m.wish_promote()}>
	{#if form}
		<p class="mb-4 text-ink-soft">{m.wish_promote_hint()}</p>
		<form bind:this={element} onsubmit={promote}>
			<fieldset disabled={action.pending} class="min-w-0">
				<GoalFields bind:form areas={choosableAreas(areas, '')} />
			</fieldset>
			<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
				{action.pending ? m.saving() : m.goal_create()}
			</button>
		</form>
	{/if}
	<VisionError error={action.error} />
</Dialog>

<script lang="ts">
	import { getTaskDay, setFocus, type Task } from '#lib/api/tasks.js';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { MAX_FOCUS, planDay, withFocus } from '#lib/tasks/day.js';
	import ErrorNote from './ErrorNote.svelte';
	import FocusPicker from './FocusPicker.svelte';
	import Loadable from './Loadable.svelte';
	import TaskRow from './TaskRow.svelte';

	let { date }: { date: string } = $props();

	const day = useResource((signal) => getTaskDay(date, { signal }));
	const action = new Action();

	function save(focus: Task[]) {
		void action.run(async () => {
			const saved = await setFocus(
				date,
				focus.map(({ id }) => id)
			);
			if (day.data) day.data = withFocus(day.data, saved);
		});
	}
</script>

<Loadable resource={day}>
	{#snippet children(tomorrow: Loaded<typeof day>)}
		{const focus = $derived(tomorrow.focus)}
		<ul>
			{#each focus as task (task.id)}
				<!-- Tomorrow's occurrence cannot be completed yet, so the row gets no date for it. -->
				<TaskRow item={{ task, occurrenceDate: null, status: task.completedAt ? 'done' : 'open' }}>
					{#snippet actions()}
						<button
							type="button"
							class="button"
							aria-disabled={action.pending}
							aria-label={m.focus_remove_label({ title: task.title })}
							onclick={() => save(focus.filter((other) => other !== task))}
						>
							{m.focus_remove()}
						</button>
					{/snippet}
				</TaskRow>
			{:else}
				<li class="py-3 text-muted-foreground">{m.tomorrow_focus_empty()}</li>
			{/each}
		</ul>
		{#if focus.length >= MAX_FOCUS}
			<p class="mt-2 text-sm text-muted-foreground">{m.focus_full()}</p>
		{/if}
		<ErrorNote error={action.error} />
		<h3 class="mt-4 font-semibold">{m.focus_pick_other()}</h3>
		<FocusPicker
			{focus}
			recurring={planDay(tomorrow)
				.open.filter(({ occurrenceDate }) => occurrenceDate !== null)
				.map(({ task }) => task)}
			pending={action.pending}
			onchoose={(task: Task) => save([...focus, task])}
		/>
	{/snippet}
</Loadable>

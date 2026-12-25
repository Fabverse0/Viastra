<script lang="ts">
	import type { Task } from '#lib/api/tasks.js';
	import type { Action } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { MAX_FOCUS } from '#lib/tasks/day.js';
	import ErrorNote from './ErrorNote.svelte';
	import FocusPicker from './FocusPicker.svelte';
	import TaskRow from './TaskRow.svelte';

	let {
		today,
		focus,
		first,
		empty,
		action,
		onsave
	}: {
		today: string;
		focus: Task[];
		/** Tasks of the day itself, which are offered first. */
		first: Task[];
		empty: string;
		action: Action;
		onsave: (focus: Task[]) => void;
	} = $props();
</script>

<section>
	<h2 class="mt-4 text-heading">{m.today_chosen()}</h2>
	<ul>
		{#each focus as task (task.id)}
			<TaskRow
				item={{ task, occurrenceDate: null, status: task.completedAt ? 'done' : 'open' }}
				completable={false}
				{today}
			>
				{#snippet actions()}
					<button
						type="button"
						class="button shrink-0"
						aria-disabled={action.pending}
						aria-label={m.focus_remove_label({ title: task.title })}
						onclick={() => onsave(focus.filter((other) => other !== task))}
					>
						{m.focus_remove()}
					</button>
				{/snippet}
			</TaskRow>
		{:else}
			<li class="py-3 text-muted-foreground">{empty}</li>
		{/each}
	</ul>
	<ErrorNote error={action.error} />
</section>
<section>
	<h2 class="mt-5 text-heading">{m.focus_pick_other()}</h2>
	{#if focus.length >= MAX_FOCUS}
		<p class="mt-1 text-caption text-muted-foreground">{m.focus_full()}</p>
	{/if}
	<FocusPicker
		{today}
		{focus}
		{first}
		pending={action.pending}
		onchoose={(task: Task) => onsave([...focus, task])}
	/>
</section>

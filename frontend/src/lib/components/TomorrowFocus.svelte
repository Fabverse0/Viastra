<script lang="ts">
	import { getTaskDay, setFocus, type Task } from '#lib/api/tasks.js';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { addDays } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { planDay, withFocus } from '#lib/tasks/day.js';
	import FocusChooser from './FocusChooser.svelte';
	import Loadable from './Loadable.svelte';

	let { date }: { date: string } = $props();

	const day = useResource((signal) => getTaskDay(date, { signal }));
	const action = new Action();

	function save(focus: Task[]) {
		const ids = focus.map(({ id }) => id);
		void action.run(
			() => setFocus(date, ids),
			(saved) => {
				if (day.data) day.data = withFocus(day.data, saved);
			}
		);
	}
</script>

<Loadable resource={day}>
	{#snippet children(tomorrow: Loaded<typeof day>)}
		<FocusChooser
			today={addDays(date, -1)}
			focus={tomorrow.focus}
			first={planDay(tomorrow).open.map(({ task }) => task)}
			empty={m.tomorrow_focus_empty()}
			{action}
			onsave={save}
		/>
	{/snippet}
</Loadable>

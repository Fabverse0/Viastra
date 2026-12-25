<script lang="ts">
	import type { MilestoneForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';

	let { form = $bindable() }: { form: MilestoneForm } = $props();

	const id = $props.id();
</script>

<div class="space-y-4">
	<div>
		<label for="{id}-title" class="mb-1.5 block text-sm font-semibold">{m.task_title()}</label>
		<input
			id="{id}-title"
			class="field"
			bind:value={form.title}
			required
			maxlength="200"
			autocomplete="off"
		/>
	</div>
	<div>
		<label for="{id}-due" class="mb-1.5 block text-sm font-semibold">{m.task_due()}</label>
		<input
			id="{id}-due"
			type="date"
			class="field"
			bind:value={form.dueDate}
			min="2000-01-01"
			max="2099-12-31"
		/>
	</div>
	<label class="choice">
		<input type="checkbox" bind:checked={form.celebrate} />
		{m.milestone_celebrate()}
	</label>
</div>

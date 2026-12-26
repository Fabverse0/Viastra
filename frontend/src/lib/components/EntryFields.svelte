<script lang="ts">
	import type { EntryForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import NumberField from './ui/NumberField.svelte';

	let {
		form = $bindable(),
		unit,
		today
	}: { form: EntryForm; unit: string; today: string } = $props();

	const id = $props.id();
</script>

<div class="grid gap-4 sm:grid-cols-2">
	<NumberField
		bind:value={form.value}
		label={unit ? m.entry_value_unit({ unit }) : m.entry_value()}
		required
	/>
	<div>
		<label for="{id}-date" class="mb-1.5 block text-sm font-semibold">{m.entry_date()}</label>
		<input
			id="{id}-date"
			type="date"
			class="field"
			bind:value={form.date}
			min="2000-01-01"
			max={today}
			required
		/>
	</div>
	<div class="sm:col-span-2">
		<label for="{id}-note" class="mb-1.5 block text-sm font-semibold">{m.entry_note()}</label>
		<textarea id="{id}-note" class="field" rows="2" maxlength="10000" bind:value={form.note}
		></textarea>
	</div>
</div>

<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import { areaLabel, progressTypes } from '#lib/goals/describe.js';
	import type { GoalForm } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import NumberField from './ui/NumberField.svelte';

	let {
		form = $bindable(),
		areas
	}: {
		form: GoalForm;
		/**
		 * Areas that can be chosen. Include the one that is chosen now, even from the archive.
		 * Undefined while they load.
		 */
		areas: Area[] | undefined;
	} = $props();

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
		<label for="{id}-area" class="mb-1.5 block text-sm font-semibold">{m.task_area()}</label>
		<select id="{id}-area" class="field" bind:value={form.areaId} required>
			<option value="" disabled>{areas ? m.goal_choose_area() : m.loading()}</option>
			{#each areas ?? [] as area (area.id)}
				<option value={area.id}>
					{areaLabel(area)}
				</option>
			{/each}
		</select>
	</div>
	<div class="grid gap-4 sm:grid-cols-2">
		<div>
			<label for="{id}-start" class="mb-1.5 block text-sm font-semibold">{m.goal_start()}</label>
			<input
				id="{id}-start"
				type="date"
				class="field"
				bind:value={form.startDate}
				min="2000-01-01"
				max="2099-12-31"
				required
			/>
		</div>
		<div>
			<label for="{id}-end" class="mb-1.5 block text-sm font-semibold">{m.goal_end()}</label>
			<input
				id="{id}-end"
				type="date"
				class="field"
				bind:value={form.endDate}
				min={form.startDate}
				max="2099-12-31"
				required
			/>
		</div>
	</div>
	<fieldset>
		<legend class="mb-1 text-sm font-semibold">{m.goal_progress_type()}</legend>
		{#each progressTypes as type (type.value)}
			<label class="choice">
				<input type="radio" bind:group={form.progressType} value={type.value} />
				{type.label()}
			</label>
		{/each}
	</fieldset>
	{#if form.progressType === 'target'}
		<div class="grid gap-4 sm:grid-cols-2">
			<NumberField bind:value={form.targetValue} label={m.goal_target()} required />
			<div>
				<label for="{id}-unit" class="mb-1.5 block text-sm font-semibold">{m.goal_unit()}</label>
				<input
					id="{id}-unit"
					class="field"
					bind:value={form.unit}
					maxlength="50"
					autocomplete="off"
				/>
			</div>
		</div>
	{/if}
	<div>
		<label for="{id}-description" class="mb-1.5 block text-sm font-semibold">
			{m.goal_description()}
		</label>
		<textarea
			id="{id}-description"
			class="field"
			rows="4"
			maxlength="10000"
			bind:value={form.description}></textarea>
	</div>
</div>

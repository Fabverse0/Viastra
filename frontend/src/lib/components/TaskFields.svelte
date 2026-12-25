<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import { formatDay, weekdayName } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { describeRule, describeSkipped, frequencyLabels } from '#lib/tasks/describe.js';
	import type { TaskForm } from '#lib/tasks/form.js';
	import { buildRule, frequencies, weekdays } from '#lib/tasks/recurrence.js';

	let {
		form = $bindable(),
		areas,
		archivedArea,
		linked = false,
		customRule = null,
		movedStart
	}: {
		form: TaskForm;
		/** Areas that can be chosen. */
		areas: Area[];
		/** The area of the task, when it is no longer among them. */
		archivedArea?: Area;
		/** Whether the task belongs to a milestone. */
		linked?: boolean;
		/** The stored rule, when the form cannot show it. */
		customRule?: string | null;
		/** Where the rule will start, when that is not the start in the form. */
		movedStart?: string;
	} = $props();

	const id = $props.id();
	const start = $derived(movedStart ?? form.start);
	const skipped = $derived(describeSkipped(form.repeat.frequency, start));
</script>

<div class="fields space-y-4">
	<div>
		<label for="{id}-title">{m.task_title()}</label>
		<input
			id="{id}-title"
			class="field"
			bind:value={form.title}
			required
			maxlength="200"
			autocomplete="off"
		/>
	</div>

	{#if linked}
		<p class="text-sm text-muted-foreground">{m.task_milestone_linked()}</p>
	{:else}
		<div>
			<label for="{id}-area">{m.task_area()}</label>
			<select id="{id}-area" class="field" bind:value={form.areaId}>
				<option value="">{m.task_no_area()}</option>
				{#each areas as area (area.id)}
					<option value={area.id}>{area.name}</option>
				{/each}
				{#if archivedArea}
					<option value={archivedArea.id}>
						{m.task_area_archived({ name: archivedArea.name })}
					</option>
				{/if}
			</select>
		</div>
	{/if}

	<fieldset>
		<legend>{m.task_schedule()}</legend>
		<div class="flex flex-wrap gap-x-6">
			<label class="choice">
				<input type="radio" bind:group={form.schedule} value="once" />
				{m.task_once()}
			</label>
			<label class="choice">
				<input type="radio" bind:group={form.schedule} value="repeat" />
				{m.task_repeat()}
			</label>
			{#if customRule !== null}
				<label class="choice">
					<input type="radio" bind:group={form.schedule} value="custom" />
					{m.task_custom()}
				</label>
			{/if}
		</div>
	</fieldset>

	{#if form.schedule === 'once'}
		<div>
			<label for="{id}-due">{m.task_due()}</label>
			<input
				id="{id}-due"
				type="date"
				class="field"
				bind:value={form.dueDate}
				min="2000-01-01"
				max="2099-12-31"
			/>
		</div>
	{:else}
		{#if form.schedule === 'repeat'}
			<div class="grid grid-cols-2 gap-4">
				<div>
					<label for="{id}-interval">{m.task_interval()}</label>
					<input
						id="{id}-interval"
						type="number"
						class="field"
						bind:value={form.repeat.interval}
						min="1"
						max="999"
						required
					/>
				</div>
				<div>
					<label for="{id}-frequency">{m.task_frequency()}</label>
					<select id="{id}-frequency" class="field" bind:value={form.repeat.frequency}>
						{#each frequencies as frequency (frequency)}
							<option value={frequency}>{frequencyLabels[frequency]()}</option>
						{/each}
					</select>
				</div>
			</div>
			{#if form.repeat.frequency === 'WEEKLY'}
				<fieldset>
					<legend>{m.task_weekdays()}</legend>
					<div class="flex flex-wrap gap-x-4">
						{#each weekdays as day, index (day)}
							<label class="choice">
								<input type="checkbox" bind:group={form.repeat.weekdays} value={day} />
								{weekdayName(index)}
							</label>
						{/each}
					</div>
				</fieldset>
			{/if}
		{:else if customRule !== null}
			<p class="text-sm wrap-anywhere text-muted-foreground">
				{m.task_custom_detail({ rule: customRule })}
			</p>
		{/if}
		<div class="grid gap-4 sm:grid-cols-2">
			<div>
				<label for="{id}-start">{m.task_start()}</label>
				<input
					id="{id}-start"
					type="date"
					class="field"
					bind:value={form.start}
					min="2000-01-01"
					max="2099-12-31"
					required
				/>
			</div>
			{#if form.schedule === 'repeat'}
				<div>
					<label for="{id}-until">{m.task_until()}</label>
					<input
						id="{id}-until"
						type="date"
						class="field"
						bind:value={form.repeat.until}
						min={form.start}
						max="2099-12-31"
					/>
				</div>
			{/if}
		</div>
		{#if form.schedule === 'repeat' && form.repeat.interval >= 1}
			<div class="text-sm text-muted-foreground">
				<p>{describeRule(buildRule(form.repeat), start)}</p>
				{#if skipped}<p>{skipped}</p>{/if}
				<p role="status">
					{movedStart ? m.task_start_moves({ date: formatDay(movedStart) }) : ''}
				</p>
			</div>
		{/if}
	{/if}

	<div>
		<label for="{id}-notes">{m.task_notes()}</label>
		<textarea id="{id}-notes" class="field" rows="5" bind:value={form.notes}></textarea>
	</div>
</div>

<style>
	.fields :global(:is(label:not(.choice), legend)) {
		display: block;
		margin-bottom: 0.25rem;
		font-size: 0.875rem;
		font-weight: 600;
	}
	/* Grows with what is written, so that a phone never scrolls inside a small box. */
	textarea {
		field-sizing: content;
		min-height: 8rem;
	}
</style>

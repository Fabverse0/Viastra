<script lang="ts">
	import { formatNearDay, weekdayName } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { describeRule, describeSkipped, frequencyLabels } from '#lib/tasks/describe.js';
	import { buildRule, frequencies, weekdays, type Repeat } from '#lib/tasks/recurrence.js';

	let {
		repeat = $bindable(),
		start,
		first,
		today
	}: {
		repeat: Repeat;
		/** The start in the form, and the first date that the rule gives from there on. */
		start: string;
		first: string;
		today: string;
	} = $props();

	const id = $props.id();
	const skipped = $derived(describeSkipped(repeat.frequency, first));
</script>

<div class="space-y-3.5">
	<div class="grid grid-cols-2 gap-3">
		<div>
			<label for="{id}-interval">{m.task_interval()}</label>
			<input
				id="{id}-interval"
				type="number"
				inputmode="numeric"
				class="field"
				min="1"
				max="999"
				required
				bind:value={repeat.interval}
			/>
		</div>
		<div>
			<label for="{id}-frequency">{m.task_frequency()}</label>
			<select id="{id}-frequency" class="field" bind:value={repeat.frequency}>
				{#each frequencies as frequency (frequency)}
					<option value={frequency}>{frequencyLabels[frequency]()}</option>
				{/each}
			</select>
		</div>
	</div>
	{#if repeat.frequency === 'WEEKLY'}
		<fieldset>
			<legend>{m.task_weekdays()}</legend>
			<div class="days">
				{#each weekdays as day, index (day)}
					<label class="day">
						<input type="checkbox" class="sr-only" bind:group={repeat.weekdays} value={day} />
						<span aria-hidden="true">{weekdayName(index).slice(0, 3)}</span>
						<span class="sr-only">{weekdayName(index)}</span>
					</label>
				{/each}
			</div>
		</fieldset>
	{/if}
	<div>
		<label for="{id}-until">{m.task_until()}</label>
		<input
			id="{id}-until"
			type="date"
			class="field"
			min={first || start}
			max="2099-12-31"
			bind:value={repeat.until}
		/>
	</div>
	{#if repeat.interval >= 1 && first}
		<div role="status" class="text-caption text-ink-soft">
			<p>{describeRule(buildRule(repeat), first)}.</p>
			{#if skipped}<p>{skipped}</p>{/if}
			{#if first !== start}
				<p class="text-ink">{m.event_first({ date: formatNearDay(first, today) })}</p>
			{/if}
		</div>
	{/if}
</div>

<style>
	label:not(.day),
	legend {
		display: block;
		margin-bottom: 0.3125rem;
		font-size: 0.875rem;
		font-weight: 600;
	}
	.days {
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		gap: 0.25rem;
	}
	.day {
		display: grid;
		place-items: center;
		min-height: 2.75rem;
		border-radius: 0.875rem;
		background: var(--color-wash);
		font-size: 0.875rem;
		font-weight: 600;
		cursor: pointer;
	}
	.day:has(:checked) {
		background: var(--color-ink);
		color: var(--color-on-ink);
	}
	.day:has(:focus-visible) {
		outline: 3px solid var(--color-focus-ring);
		outline-offset: 2px;
	}
</style>

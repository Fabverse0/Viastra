<script lang="ts">
	import { endsTooEarly, withStart, type Times } from '#lib/calendar/event-form.js';
	import { nightText } from '#lib/calendar/describe.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		times,
		allDay,
		early,
		onchange
	}: { times: Times; allDay: boolean; early?: boolean; onchange: (times: Times) => void } =
		$props();

	const id = $props.id();
	const invalidRange = $derived(early ?? endsTooEarly({ ...times, allDay }));
	const night = $derived(
		allDay
			? undefined
			: (nightText(times.startDate, times.startTime) ?? nightText(times.endDate, times.endTime))
	);
</script>

<div class="grid grid-cols-2 gap-x-3 gap-y-3.5">
	<div class={{ 'col-span-2 sm:col-span-1': allDay }}>
		<label for="{id}-start">{m.event_start_date()}</label>
		<input
			id="{id}-start"
			type="date"
			class="field"
			min="2000-01-01"
			max="2099-12-31"
			required
			bind:value={
				() => times.startDate, (value) => onchange(withStart(times, value, times.startTime))
			}
		/>
	</div>
	{#if !allDay}
		<div>
			<label for="{id}-from">{m.event_start_time()}</label>
			<input
				id="{id}-from"
				type="time"
				class="field"
				required
				aria-describedby={night ? `${id}-night` : undefined}
				bind:value={
					() => times.startTime, (value) => onchange(withStart(times, times.startDate, value))
				}
			/>
		</div>
	{/if}
	<div class={{ 'col-span-2 sm:col-span-1': allDay }}>
		<label for="{id}-end">{m.event_end_date()}</label>
		<input
			id="{id}-end"
			type="date"
			class="field"
			min={times.startDate || '2000-01-01'}
			max="2099-12-31"
			required
			aria-invalid={invalidRange || undefined}
			aria-describedby={invalidRange ? `${id}-early` : undefined}
			bind:value={() => times.endDate, (endDate) => onchange({ ...times, endDate })}
		/>
	</div>
	{#if !allDay}
		<div>
			<label for="{id}-to">{m.event_end_time()}</label>
			<input
				id="{id}-to"
				type="time"
				class="field"
				required
				aria-invalid={invalidRange || undefined}
				aria-describedby={invalidRange ? `${id}-early` : undefined}
				bind:value={() => times.endTime, (endTime) => onchange({ ...times, endTime })}
			/>
		</div>
	{/if}
</div>
<div role="status" class="text-caption">
	{#if night}<p id="{id}-night" class="mt-2 text-ink-soft">{night}</p>{/if}
	{#if invalidRange}
		<p id="{id}-early" class="mt-2 text-late">
			{allDay ? m.event_too_early_days() : m.event_too_early()}
		</p>
	{/if}
</div>

<style>
	label {
		display: block;
		margin-bottom: 0.3125rem;
		font-size: 0.875rem;
		font-weight: 600;
	}
	/* Some phones center these, and give them a width of their own. */
	input {
		padding-inline: 0.75rem;
		text-align: left;
		-webkit-appearance: none;
		appearance: none;
		font-variant-numeric: tabular-nums;
	}
	@media (width < 22.5rem) {
		input {
			padding-inline: 0.5rem;
			letter-spacing: -0.02em;
		}
	}
</style>

<script lang="ts">
	import { nightText } from '#lib/calendar/describe.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		date,
		startTime,
		endTime,
		hasHours = true,
		ondate,
		onstart,
		onend
	}: {
		date: string;
		startTime: string;
		endTime: string;
		hasHours?: boolean;
		ondate: (date: string) => void;
		onstart: (time: string) => void;
		onend: (time: string) => void;
	} = $props();

	const id = $props.id();
	const same = $derived(hasHours && startTime !== '' && startTime === endTime);
	const night = $derived(hasHours ? nightText(date, startTime) : undefined);
</script>

<div class="grid grid-cols-2 gap-x-3 gap-y-3.5">
	<div class="col-span-2">
		<label for="{id}-date">{m.calendar_plan_date()}</label>
		<input
			id="{id}-date"
			type="date"
			class="field"
			min="2000-01-01"
			max="2099-12-31"
			required
			bind:value={() => date, ondate}
		/>
	</div>
	{#if hasHours}
		<div>
			<label for="{id}-from">{m.calendar_plan_start()}</label>
			<input
				id="{id}-from"
				type="time"
				class="field"
				required
				bind:value={() => startTime, onstart}
			/>
		</div>
		<div>
			<label for="{id}-to">{m.calendar_plan_end()}</label>
			<input
				id="{id}-to"
				type="time"
				class="field"
				required
				aria-invalid={same || undefined}
				bind:value={() => endTime, onend}
			/>
		</div>
	{/if}
</div>
<div role="status" class="text-caption">
	{#if night}<p class="mt-2 text-ink-soft">{night}</p>{/if}
	{#if same}<p class="mt-2 text-late">{m.calendar_plan_same()}</p>{/if}
</div>

<style>
	label {
		display: block;
		margin-bottom: 0.3125rem;
		font-size: 0.875rem;
		font-weight: 600;
	}
	input {
		text-align: left;
		-webkit-appearance: none;
		appearance: none;
		font-variant-numeric: tabular-nums;
	}
</style>

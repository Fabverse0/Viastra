<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import AreaIcon from '#lib/components/ui/AreaIcon.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { areaTones } from '#lib/areas/look.js';
	import { firstDate, withStart, type EventForm, type Times } from '#lib/calendar/event-form.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import Markdown from '#lib/markdown/Markdown.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import PlanFields from './PlanFields.svelte';
	import RepeatFields from './RepeatFields.svelte';
	import TimeFields from './TimeFields.svelte';

	let {
		form = $bindable(),
		areas,
		today,
		task = false,
		customRule = null,
		invalidRange,
		startsReading = false
	}: {
		form: EventForm;
		/** Areas that can be chosen. Include the one that is chosen now, even from the archive. */
		areas: Area[];
		today: string;
		/** A task has a plan on one day, so it does not repeat or last whole days here. */
		task?: boolean;
		/** The stored rule, when the form cannot show it. */
		customRule?: string | null;
		/** Shows notes that are there already as they look, instead of as Markdown. */
		startsReading?: boolean;
		invalidRange?: boolean;
	} = $props();

	const id = $props.id();
	// Only where it starts. The tabs decide from then on.
	// svelte-ignore state_referenced_locally
	let preview = $state(startsReading && form.notes.trim() !== '');

	/** The fields for the time get the whole form, and only these four come back changed. */
	function setTimes({ startDate, startTime, endDate, endTime }: Times) {
		Object.assign(form, { startDate, startTime, endDate, endTime });
	}
</script>

<div class="space-y-4">
	<div>
		<label for="{id}-title" class="label">{m.event_title()}</label>
		<input
			id="{id}-title"
			class="field"
			bind:value={form.title}
			required
			maxlength="200"
			autocomplete="off"
		/>
	</div>

	{#if task}
		<PlanFields
			date={form.startDate}
			startTime={form.startTime}
			endTime={form.endTime}
			ondate={(date: string) => setTimes(withStart(form, date, form.startTime))}
			onstart={(time: string) => setTimes(withStart(form, form.startDate, time))}
			onend={(time: string) => (form.endTime = time)}
		/>
	{:else}
		<div role="group" aria-label={m.event_when()}>
			<label class="choice">
				<input type="checkbox" bind:checked={form.allDay} />
				{m.event_all_day()}
			</label>
			<div class="mt-1.5">
				<TimeFields times={form} allDay={form.allDay} early={invalidRange} onchange={setTimes} />
			</div>
		</div>

		<div role="group" aria-label={m.event_repeats()}>
			{#if customRule !== null}
				<div class="flex flex-wrap gap-x-6">
					{#each [{ value: 'custom', label: m.event_custom_rule }, { value: 'repeat', label: m.event_repeats }, { value: 'once', label: m.task_once }] as { value, label } (value)}
						<label class="choice">
							<input type="radio" bind:group={form.schedule} {value} />
							{label()}
						</label>
					{/each}
				</div>
				{#if form.schedule === 'custom'}
					<p class="text-caption wrap-anywhere text-ink-soft">
						{m.event_custom_detail({ rule: customRule })}
					</p>
				{/if}
			{:else}
				<label class="choice">
					<input
						type="checkbox"
						bind:checked={
							() => form.schedule === 'repeat',
							(checked) => (form.schedule = checked ? 'repeat' : 'once')
						}
					/>
					{m.event_repeats()}
				</label>
			{/if}
			{#if form.schedule === 'repeat'}
				<div class="mt-1.5">
					<RepeatFields
						bind:repeat={form.repeat}
						start={form.startDate}
						first={firstDate(form)}
						{today}
					/>
				</div>
			{/if}
		</div>
	{/if}

	<fieldset>
		<legend class="label">{m.event_area()}</legend>
		<div class="flex flex-wrap gap-1.5">
			{#each [undefined, ...areas] as area (area?.id ?? '')}
				<label class="area" style:--soft={areaTones[area?.color ?? 'gray'].soft}>
					<input
						type="radio"
						class="sr-only"
						name="{id}-area"
						bind:group={form.areaId}
						value={area?.id ?? ''}
					/>
					<AreaIcon {area} size="1.125rem" />
					<span class="min-w-0 wrap-anywhere">{area ? areaLabel(area) : m.ui_no_area()}</span>
				</label>
			{/each}
		</div>
	</fieldset>

	<div>
		<div class="mb-1.5 flex flex-wrap items-center justify-between gap-2">
			<label for="{id}-notes" class="text-caption font-semibold">{m.event_notes()}</label>
			<Tabs
				items={[
					{ value: 'edit', label: m.note_edit() },
					{ value: 'preview', label: m.note_preview() }
				]}
				value={preview ? 'preview' : 'edit'}
				label={m.event_notes_mode()}
				size="small"
				onchange={(value: string) => (preview = value === 'preview')}
			/>
		</div>
		<textarea
			id="{id}-notes"
			class="field notes"
			hidden={preview}
			rows="4"
			maxlength="10000"
			bind:value={form.notes}></textarea>
		{#if preview}
			<div class="notes rounded-field bg-wash px-3.5 py-2.5">
				{#if form.notes.trim()}
					<Markdown source={form.notes} />
				{:else}
					<p class="text-ink-soft">{m.note_preview_empty()}</p>
				{/if}
			</div>
		{/if}
	</div>
</div>

<style>
	.label {
		display: block;
		margin-bottom: 0.3125rem;
		font-size: 0.875rem;
		font-weight: 600;
	}
	.area {
		display: flex;
		align-items: center;
		gap: 0.4375rem;
		min-width: 0;
		min-height: 2.75rem;
		padding: 0.25rem 0.8125rem;
		border: 2px solid transparent;
		border-radius: var(--radius-block);
		background: var(--soft);
		font-size: 0.9375rem;
		font-weight: 600;
		line-height: 1.2;
		cursor: pointer;
	}
	.area:has(:checked) {
		border-color: var(--color-ink);
	}
	.area:has(:focus-visible) {
		outline: 3px solid var(--color-focus-ring);
		outline-offset: 2px;
	}
	.notes {
		min-height: 6.5rem;
		line-height: 1.6;
	}
	textarea {
		field-sizing: content;
	}
</style>

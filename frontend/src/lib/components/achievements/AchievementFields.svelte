<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import type { AchievementForm } from '#lib/achievements/form.js';
	import { fieldLabels } from '#lib/achievements/labels.js';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { areaLabel } from '#lib/goals/describe.js';
	import Markdown from '#lib/markdown/Markdown.svelte';
	import { m } from '#lib/paraglide/messages.js';

	let {
		form = $bindable(),
		areas,
		lastDay
	}: {
		form: AchievementForm;
		/** Areas that can be chosen. Include the one that is chosen now, even from the archive. */
		areas: Area[];
		/** The latest date that can be chosen. */
		lastDay: string;
	} = $props();

	const id = $props.id();
	let preview = $state(false);
</script>

<div class="space-y-4">
	<div>
		<label for="{id}-title" class="mb-1.5 block text-sm font-semibold">{fieldLabels.title()}</label>
		<input
			id="{id}-title"
			class="field"
			bind:value={form.title}
			required
			maxlength="200"
			autocomplete="off"
		/>
	</div>
	<div class="grid gap-4 sm:grid-cols-2">
		<div class="min-w-0">
			<label for="{id}-date" class="mb-1.5 block text-sm font-semibold">{fieldLabels.date()}</label>
			<input
				id="{id}-date"
				type="date"
				class="field"
				bind:value={form.date}
				max={lastDay}
				required
			/>
		</div>
		<div class="min-w-0">
			<label for="{id}-area" class="mb-1.5 block text-sm font-semibold">
				{fieldLabels.areaId()}
			</label>
			<select id="{id}-area" class="field" bind:value={form.areaId}>
				<option value="">{m.ui_no_area()}</option>
				{#each areas as area (area.id)}
					<option value={area.id}>{areaLabel(area)}</option>
				{/each}
			</select>
		</div>
	</div>
	<div>
		<label for="{id}-description" class="mb-1.5 block text-sm font-semibold">
			{fieldLabels.description()}
		</label>
		<div class="mb-2">
			<Tabs
				items={[
					{ value: 'edit', label: m.note_edit() },
					{ value: 'preview', label: m.note_preview() }
				]}
				value={preview ? 'preview' : 'edit'}
				label={m.achievement_description_mode()}
				size="small"
				onchange={(value) => (preview = value === 'preview')}
			/>
		</div>
		<textarea
			id="{id}-description"
			class="field description"
			hidden={preview}
			rows="5"
			maxlength="10000"
			bind:value={form.description}></textarea>
		{#if preview}
			<div class="description rounded-field bg-wash px-3.5 py-2.5">
				{#if form.description.trim()}
					<Markdown source={form.description} />
				{:else}
					<p class="text-ink-soft">{m.note_preview_empty()}</p>
				{/if}
			</div>
		{/if}
	</div>
</div>

<style>
	.description {
		min-height: 8.5rem;
		line-height: 1.6;
	}
	textarea {
		field-sizing: content;
	}
</style>

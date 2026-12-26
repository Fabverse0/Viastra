<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import { webAddress, type VisionForm } from '#lib/vision/form.js';
	import { validity } from '#lib/vision/validity.js';

	let {
		form = $bindable(),
		areas
	}: {
		form: VisionForm;
		/** Areas that can be chosen. Include the one that is chosen now, even from the archive. */
		areas: Area[];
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
		<label for="{id}-picture" class="mb-1.5 block text-sm font-semibold">
			{m.vision_picture()}
		</label>
		<input
			id="{id}-picture"
			class="field"
			inputmode="url"
			bind:value={form.imageUrl}
			autocomplete="off"
			autocapitalize="none"
			spellcheck="false"
			aria-describedby="{id}-picture-hint"
			{@attach validity(webAddress(form.imageUrl) === undefined ? m.vision_error_address() : '')}
		/>
		<p id="{id}-picture-hint" class="mt-1 text-caption text-ink-soft">
			{m.vision_picture_hint()}
		</p>
	</div>
	<div>
		<label for="{id}-area" class="mb-1.5 block text-sm font-semibold">{m.task_area()}</label>
		<select id="{id}-area" class="field" bind:value={form.areaId}>
			<option value="">{m.ui_no_area()}</option>
			{#each areas as area (area.id)}
				<option value={area.id}>{areaLabel(area)}</option>
			{/each}
		</select>
	</div>
	<div>
		<label for="{id}-description" class="mb-1.5 block text-sm font-semibold">
			{m.vision_description()}
		</label>
		<textarea
			id="{id}-description"
			class="field"
			rows="4"
			maxlength="10000"
			bind:value={form.description}></textarea>
	</div>
</div>

<script lang="ts">
	import {
		accessHints,
		dayChoices,
		isMoneyArea,
		toggled,
		type AccessForm,
		type AccessHint
	} from '#lib/ai/access.js';
	import { kindLabels } from '#lib/ai/labels.js';
	import { aiKinds, type AiKind } from '#lib/api/ai.js';
	import type { Area } from '#lib/api/areas.js';
	import AreaLabel from '#lib/components/ui/AreaLabel.svelte';
	import { areaLabel } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		form = $bindable(),
		days = $bindable(),
		areas
	}: {
		form: AccessForm;
		/** Undefined for a token that exists, whose end cannot be changed. */
		days?: string;
		areas: Area[];
	} = $props();

	const id = $props.id();
	const byArea: AiKind[] = ['goals', 'tasks', 'achievements'];
	const free: AiKind[] = ['notes', 'daily_log', 'reviews', 'timeline'];
	const money = $derived(areas.filter(isMoneyArea));
	const others = $derived(areas.filter((area) => !isMoneyArea(area)));
	const hints = $derived(accessHints(form));
	const hintTexts: Record<AccessHint, () => string> = {
		no_area: m.ai_hint_no_area,
		timeline_alone: m.ai_hint_timeline
	};
</script>

{#snippet kindChoice(kind: AiKind)}
	<label class="choice items-start! py-2">
		<input
			type="checkbox"
			checked={form.kinds.includes(kind)}
			onchange={(event) =>
				(form.kinds = toggled(form.kinds, kind, event.currentTarget.checked, aiKinds))}
		/>
		<span class="min-w-0">
			<span class="block font-semibold">{kindLabels[kind].label()}</span>
			<span class="block text-caption text-ink-soft">{kindLabels[kind].detail()}</span>
		</span>
	</label>
{/snippet}
{#snippet areaChoice(area: Area, detail = '')}
	<label class={['choice', detail && 'items-start! py-2']}>
		<input
			type="checkbox"
			checked={form.areaIds.includes(area.id)}
			onchange={(event) =>
				(form.areaIds = toggled(form.areaIds, area.id, event.currentTarget.checked))}
		/>
		<span class="min-w-0">
			<AreaLabel area={{ ...area, name: areaLabel(area) }} />
			{#if detail}<span class="block text-caption text-ink-soft">{detail}</span>{/if}
		</span>
	</label>
{/snippet}

<label class="block text-sm font-semibold" for="{id}-name">{m.ai_form_name()}</label>
<input
	id="{id}-name"
	class="field mt-1"
	maxlength="100"
	autocomplete="off"
	aria-describedby="{id}-name-hint"
	data-autofocus
	bind:value={form.name}
/>
<p id="{id}-name-hint" class="mt-1 text-caption text-ink-soft">{m.ai_form_name_hint()}</p>

{#if days !== undefined}
	<label class="mt-4 block text-sm font-semibold" for="{id}-days">{m.ai_form_days()}</label>
	<select id="{id}-days" class="field mt-1" aria-describedby="{id}-days-hint" bind:value={days}>
		<option value="">{m.ai_form_days_choose()}</option>
		{#each dayChoices as count (count)}
			<option value={String(count)}>
				{count === 1 ? m.ai_form_day_option() : m.ai_form_days_option({ count })}
			</option>
		{/each}
	</select>
	<p id="{id}-days-hint" class="mt-1 text-caption text-ink-soft">{m.ai_form_days_hint()}</p>
{/if}

<fieldset class="mt-6 min-w-0">
	<legend class="text-heading">{m.ai_form_kinds()}</legend>
	<h3 class="mt-2 text-caption text-ink-soft">{m.ai_form_by_area()}</h3>
	{#each byArea as kind (kind)}{@render kindChoice(kind)}{/each}
	<h3 class="mt-3 text-caption text-ink-soft">{m.ai_form_free()}</h3>
	{#each free as kind (kind)}{@render kindChoice(kind)}{/each}
	<p class="mt-1 rounded-block bg-wash p-3.5 text-caption">{m.ai_form_free_warning()}</p>
</fieldset>

<fieldset class="mt-6 min-w-0">
	<legend class="text-heading">{m.ai_form_areas()}</legend>
	<p class="mt-1 mb-1 text-caption text-ink-soft">{m.ai_form_areas_hint()}</p>
	{#each others as area (area.id)}{@render areaChoice(area)}{/each}
	<label class="choice">
		<input type="checkbox" bind:checked={form.withoutArea} />
		{m.ai_form_without_area()}
	</label>
</fieldset>

<fieldset class="mt-6 min-w-0 rounded-block border-[1.5px] border-line p-4">
	<legend class="-ml-1.5 px-1.5 text-heading">{m.ai_form_private()}</legend>
	<p class="mb-1 text-caption">{m.ai_form_private_text()}</p>
	{@render kindChoice('mood')}
	{#each money as area (area.id)}{@render areaChoice(area, m.ai_form_money_hint())}{/each}
</fieldset>

<div class="mt-4" role="status">
	{#each hints as hint (hint)}<p class="py-1 text-caption">{hintTexts[hint]()}</p>{/each}
</div>

<label class="choice mt-2 items-start! border-t border-hairline pt-4!">
	<input type="checkbox" bind:checked={form.mayPropose} aria-describedby="{id}-propose" />
	<span class="min-w-0">
		<span class="block font-semibold">{m.ai_form_propose()}</span>
		<span id="{id}-propose" class="block text-caption text-ink-soft">
			{m.ai_form_propose_hint()}
		</span>
	</span>
</label>

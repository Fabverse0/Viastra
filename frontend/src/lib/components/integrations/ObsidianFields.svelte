<script lang="ts">
	import type { ObsidianPart } from '#lib/api/integrations.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		folder,
		parts,
		pending,
		onchange
	}: {
		folder: string;
		parts: ObsidianPart[];
		pending: boolean;
		onchange: (next: { folder: string; parts: ObsidianPart[] }) => void;
	} = $props();

	// Mood is apart, because it says more about a person than the rest.
	const plain: [ObsidianPart, () => string][] = [
		['goals', m.obsidian_part_goals],
		['notes', m.obsidian_part_notes],
		['dailyLog', m.obsidian_part_daily],
		['reviews', m.obsidian_part_reviews],
		['achievements', m.obsidian_part_achievements],
		['vision', m.obsidian_part_vision],
		['calendar', m.obsidian_part_calendar]
	];

	function toggle(part: ObsidianPart, on: boolean) {
		onchange({ folder, parts: on ? [...parts, part] : parts.filter((other) => other !== part) });
	}
</script>

{#snippet box(part: ObsidianPart, label: string)}
	<label class="choice">
		<input
			type="checkbox"
			checked={parts.includes(part)}
			aria-disabled={pending}
			onclick={(event) => pending && event.preventDefault()}
			onchange={(event) => toggle(part, event.currentTarget.checked)}
		/>
		{label}
	</label>
{/snippet}

<label class="grid gap-1 text-sm font-semibold">
	{m.obsidian_folder()}
	<input
		class="field"
		autocomplete="off"
		autocapitalize="off"
		spellcheck="false"
		readonly={pending}
		value={folder}
		oninput={(event) => onchange({ folder: event.currentTarget.value, parts })}
	/>
</label>
<fieldset class="min-w-0">
	<legend class="font-bold">{m.obsidian_parts()}</legend>
	<div class="grid justify-items-start">
		{#each plain as [part, label] (part)}
			{@render box(part, label())}
		{/each}
	</div>
	<div class="mt-2 grid justify-items-start border-t border-hairline pt-2">
		{@render box('mood', m.obsidian_part_mood())}
		<p class="text-caption text-ink-soft">{m.obsidian_mood_hint()}</p>
	</div>
</fieldset>
<div>
	<p class="font-bold">{m.obsidian_before()}</p>
	<ul class="list-disc pl-5">
		<li>{m.obsidian_before_history()}</li>
		<li>{m.obsidian_before_areas()}</li>
		<li>{m.obsidian_before_one_way()}</li>
	</ul>
</div>

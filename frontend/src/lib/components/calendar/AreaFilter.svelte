<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import AreaIcon from '#lib/components/ui/AreaIcon.svelte';
	import { rememberFocus } from '#lib/data/focus.js';
	import { m } from '#lib/paraglide/messages.js';
	import Check from './Check.svelte';

	let {
		areas,
		hidden,
		onchange
	}: {
		areas: Area[];
		/** An empty ID stands for things without an area. */
		hidden: string[];
		onchange: (hidden: string[]) => void;
	} = $props();

	const rows = $derived([
		...areas.map((area) => ({ id: area.id, name: area.name, area })),
		{ id: '', name: m.ui_no_area(), area: undefined }
	]);
	const count = $derived(rows.filter(({ id }) => hidden.includes(id)).length);

	function toggle(id: string, shown: boolean) {
		onchange(shown ? hidden.filter((other) => other !== id) : [...hidden, id]);
	}

	async function showAll() {
		const restoreFocus = rememberFocus();
		onchange([]);
		await restoreFocus();
	}
</script>

<section class="card">
	<h2 class="mb-1 text-heading">{m.calendar_areas()}</h2>
	<ul>
		{#each rows as { id, name, area } (id)}
			<li>
				<Check
					checked={!hidden.includes(id)}
					label={name}
					color={area?.color}
					size="list"
					onchange={(shown: boolean) => toggle(id, shown)}
				/>
				<!-- The box already has this name. A press on it works too, for a mouse or a finger. -->
				<button
					type="button"
					tabindex="-1"
					aria-hidden="true"
					onclick={() => toggle(id, hidden.includes(id))}
				>
					<AreaIcon {area} size="1.125rem" />
					<span class="min-w-0 wrap-break-word">{name}</span>
				</button>
			</li>
		{/each}
	</ul>
	{#if count > 0}
		<div class="mt-2 flex flex-wrap items-center gap-x-3">
			<p class="text-caption text-ink-soft">
				{count === 1 ? m.calendar_areas_hidden_one() : m.calendar_areas_hidden({ count })}
			</p>
			<button type="button" class="button-quiet" onclick={showAll}>
				{m.calendar_areas_show_all()}
			</button>
		</div>
	{/if}
</section>

<style>
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 8.625rem), 1fr));
		column-gap: 0.25rem;
		margin-left: -0.25rem;
	}
	li {
		display: flex;
		align-items: center;
		min-width: 0;
		min-height: 2.75rem;
	}
	button:not(.button-quiet) {
		display: flex;
		flex: 1;
		align-items: center;
		gap: 0.375rem;
		min-width: 0;
		min-height: 2.75rem;
		padding-left: 0.1875rem;
		font-size: 0.9375rem;
		font-weight: 600;
		line-height: 1.2;
		text-align: left;
	}
</style>

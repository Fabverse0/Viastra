<script lang="ts">
	import { tick } from 'svelte';
	import {
		listAreas,
		createArea,
		patchArea,
		reorderAreas,
		type Area,
		type CreateAreaInput
	} from '#lib/api/areas.js';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { areaPatch, moveArea } from '#lib/settings/preferences.js';
	import { colours, icons, settingsError } from '#lib/settings/labels.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import { m } from '#lib/paraglide/messages.js';

	const list = useResource(async (signal) => {
		const [active, archive] = await Promise.all([
			listAreas({}, { signal }),
			listAreas({ archived: true }, { signal })
		]);
		return { active: active.areas, archive: archive.areas };
	});
	const action = new Action();
	const empty: CreateAreaInput = { name: '', icon: 'circle', color: 'gray' };
	let original = $state.raw<Area>();
	let form = $state<CreateAreaInput>({ ...empty });
	let editing = $state(false);
	let notice = $state('');
	let dragging = $state('');
	let target = $state('');
	const dirty = $derived(editing && Object.keys(areaPatch(original ?? empty, form)).length > 0);
	guardUnsaved(() => dirty);

	function edit(area?: Area) {
		if (action.pending) return;
		original = area;
		const { name, color, icon } = area ?? empty;
		form = { name, color, icon };
		notice = '';
		action.error = undefined;
		editing = true;
	}

	function cancel() {
		if (action.pending || (dirty && !confirm(m.unsaved_confirm()))) return;
		editing = false;
		action.error = undefined;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (action.pending) return;
		const previous = original;
		const input = { ...form, name: form.name.trim() };
		const ok = await action.run(async () => {
			const saved = previous
				? await patchArea(previous.id, areaPatch(previous, input))
				: await createArea(input);
			original = saved;
			form = { name: saved.name, color: saved.color, icon: saved.icon };
			notice = m.area_saved({ name: saved.name });
		});
		if (ok) editing = false;
	}

	async function archiveArea(area: Area, archived: boolean) {
		if (action.pending || (dirty && !confirm(m.unsaved_confirm()))) return;
		notice = '';
		if (
			await action.run(async () => {
				const saved = await patchArea(area.id, { archived });
				notice = saved.archivedAt
					? m.area_removed({ name: saved.name })
					: m.area_restored({ name: saved.name });
			})
		) {
			editing = false;
			await tick();
			document.getElementById(archived ? 'add-area' : 'area-' + area.id)?.focus();
		}
	}

	async function move(id: string, index: number) {
		if (action.pending || list.error || !list.data) return;
		const { active } = list.data;
		const ids = moveArea(
			active.map((area) => area.id),
			id,
			index
		);
		const area = active.find((item) => item.id === id);
		if (!ids || !area) return;
		notice = '';
		if (await action.run(() => reorderAreas(ids))) {
			notice = m.area_moved({ name: area.name, position: index + 1 });
		}
	}

	function keyboard(event: KeyboardEvent, id: string, index: number) {
		if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
			event.preventDefault();
			void move(id, index + (event.key === 'ArrowUp' ? -1 : 1));
		}
	}

	function clearDrag() {
		dragging = '';
		target = '';
	}
</script>

<section class="card min-w-0">
	<div class="flex flex-wrap items-center justify-between gap-2">
		<h2>{m.area_heading()}</h2>
		<button
			id="add-area"
			class="button"
			type="button"
			aria-disabled={action.pending}
			onclick={() => edit()}
		>
			{m.area_add()}
		</button>
	</div>
	<p role="status" class="text-sm">{notice}</p>
	<p role="alert" class="text-destructive">
		{!editing && action.error ? settingsError(action.error) : ''}
	</p>
	<Loadable resource={list}>
		{#snippet children({ active, archive }: Loaded<typeof list>)}
			{#if !list.error}
				<ol class="my-3">
					{#each active as area, index (area.id)}
						<li
							class={['flex min-w-0 items-center', { target: target === area.id }]}
							ondragover={(e) => {
								if (dragging) {
									e.preventDefault();
									target = area.id;
								}
							}}
							ondrop={(e) => {
								if (dragging) {
									e.preventDefault();
									void move(dragging, index);
									clearDrag();
								}
							}}
						>
							<button
								id={'area-' + area.id}
								type="button"
								class="flex min-h-12 min-w-0 flex-1 items-center gap-3 text-left font-semibold"
								aria-label={m.area_edit({ name: area.name })}
								title={m.area_drag({ name: area.name })}
								aria-keyshortcuts="ArrowUp ArrowDown"
								aria-disabled={action.pending}
								draggable={!action.pending}
								ondragstart={(e) => {
									dragging = area.id;
									e.dataTransfer?.setData('text/plain', area.id);
								}}
								ondragend={clearDrag}
								onkeydown={(e) => keyboard(e, area.id, index)}
								onclick={() => edit(area)}
							>
								<span>{area.name}</span>
							</button>
							<button
								type="button"
								class="icon-button"
								aria-label={m.area_up({ name: area.name })}
								aria-disabled={action.pending || index === 0}
								onclick={() => move(area.id, index - 1)}
							>
								↑
							</button>
							<button
								type="button"
								class="icon-button"
								aria-label={m.area_down({ name: area.name })}
								aria-disabled={action.pending || index === active.length - 1}
								onclick={() => move(area.id, index + 1)}
							>
								↓
							</button>
						</li>
					{:else}
						<li>{m.area_empty()}</li>
					{/each}
				</ol>
				<details>
					<summary class="min-h-12 py-3 font-semibold">
						{m.area_archived()} ({archive.length})
					</summary>
					<ul>
						{#each archive as area (area.id)}
							<li class="flex flex-wrap items-center justify-between gap-2 py-1">
								<span>{area.name}</span>
								<button
									type="button"
									class="button"
									aria-disabled={action.pending}
									onclick={() => archiveArea(area, false)}
								>
									{m.area_restore()}
								</button>
							</li>
						{:else}<li class="text-ink-soft text-sm">{m.area_archive_empty()}</li>{/each}
					</ul>
				</details>
			{/if}
		{/snippet}
	</Loadable>

	{#if editing}
		<form onsubmit={save} class="grid gap-3">
			<fieldset disabled={action.pending} class="grid min-w-0 gap-3">
				<label class="grid gap-1 text-sm font-semibold">
					{m.area_name()}<input type="text" required class="field" bind:value={form.name} />
				</label>
				<label class="grid gap-1 text-sm font-semibold">
					{m.area_color()}
					<select class="field" bind:value={form.color}>
						{#each Object.entries(colours) as [value, label] (value)}
							<option {value}>{label()}</option>
						{/each}
					</select>
				</label>
				<label class="grid gap-1 text-sm font-semibold">
					{m.area_icon()}
					<select class="field" bind:value={form.icon}>
						{#each Object.entries(icons) as [value, label] (value)}
							<option {value}>{label()}</option>
						{/each}
					</select>
				</label>
			</fieldset>
			<p role="alert" class="text-destructive">{action.error ? settingsError(action.error) : ''}</p>
			<div class="flex flex-wrap gap-2">
				<button type="submit" class="button button-solid" aria-disabled={action.pending}>
					{action.pending ? m.saving() : m.area_save()}
				</button>
				<button type="button" class="button" aria-disabled={action.pending} onclick={cancel}>
					{m.area_cancel()}
				</button>
				{#if original}
					{@const area = original}
					<button
						type="button"
						class="button button-quiet"
						aria-disabled={action.pending}
						onclick={() => archiveArea(area, true)}
					>
						{m.area_archive()}
					</button>
				{/if}
			</div>
		</form>
	{/if}
</section>

<style>
	.target {
		outline: 2px solid var(--focus-ring);
		outline-offset: 2px;
	}
</style>

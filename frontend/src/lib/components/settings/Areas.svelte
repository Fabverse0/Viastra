<script lang="ts">
	import { tick } from 'svelte';
	import { SvelteMap } from 'svelte/reactivity';
	import CaretDownIcon from 'phosphor-svelte/lib/CaretDownIcon';
	import CaretUpIcon from 'phosphor-svelte/lib/CaretUpIcon';
	import PencilSimpleIcon from 'phosphor-svelte/lib/PencilSimpleIcon';
	import {
		listAreas,
		createArea,
		patchArea,
		reorderAreas,
		type Area,
		type CreateAreaInput,
		type PatchAreaInput
	} from '#lib/api/areas.js';
	import { Draft } from '#lib/data/draft.svelte.js';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { areaPatch, moveArea } from '#lib/settings/preferences.js';
	import { colours, icons, settingsError } from '#lib/settings/labels.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import AreaIcon from '#lib/components/ui/AreaIcon.svelte';
	import AreaLabel from '#lib/components/ui/AreaLabel.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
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
	const draftOf = (stored: CreateAreaInput) =>
		new Draft<CreateAreaInput, CreateAreaInput, PatchAreaInput>(
			stored,
			({ name, color, icon }) => ({ name, color, icon }),
			areaPatch
		);
	// Kept while the page is open, so that closing the dialog by accident loses nothing.
	const drafts = new SvelteMap<string, ReturnType<typeof draftOf>>();
	let draft = $state.raw(draftOf(empty));
	let original = $state.raw<Area>();
	let editing = $state(false);
	let notice = $state('');
	let dragging = $state('');
	let target = $state('');

	export function dirty() {
		return [...drafts.values()].some((kept) => kept.changed);
	}

	const discard = () => drafts.delete(original?.id ?? '');

	function edit(area?: Area) {
		if (action.pending) return;
		original = area;
		let kept = drafts.get(area?.id ?? '');
		if (kept) kept.follow(area ?? empty);
		else drafts.set(area?.id ?? '', (kept = draftOf(area ?? empty)));
		draft = kept;
		notice = '';
		action.error = undefined;
		editing = true;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (action.pending) return;
		const previous = original;
		const input = { ...draft.form, name: draft.form.name.trim() };
		if (previous && !draft.changed) {
			discard();
			editing = false;
			return;
		}
		const ok = await action.run(() =>
			previous ? patchArea(previous.id, areaPatch(draft.stored, input)) : createArea(input)
		);
		if (!ok) return;
		discard();
		editing = false;
		// Said after closing: screen readers skip the page behind an open dialog.
		notice = m.area_saved({ name: input.name });
	}

	async function setArchived(area: Area, archived: boolean) {
		if (action.pending) return;
		notice = '';
		if (archived && draft.changed && !confirm(m.area_archive_unsaved())) return;
		if (!(await action.run(() => patchArea(area.id, { archived })))) return;
		drafts.delete(area.id);
		editing = false;
		notice = archived ? m.area_removed({ name: area.name }) : m.area_restored({ name: area.name });
		// The row that had the focus moved to the other list.
		await tick();
		document.getElementById(archived ? 'add-area' : 'area-' + area.id)?.focus();
	}

	async function move(id: string, index: number) {
		if (action.pending || !list.data) return;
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

<section class="card grid min-w-0 gap-3">
	<div class="flex flex-wrap items-center justify-between gap-2">
		<h2 class="text-heading">{m.area_heading()}</h2>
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
	<Loadable resource={list}>
		{#snippet children({ active, archive }: Loaded<typeof list>)}
			<ol class="divide-y divide-hairline">
				{#each active as area, index (area.id)}
					<li
						class={[
							'flex min-w-0 items-center gap-1 rounded-field py-1',
							{ target: target === area.id }
						]}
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
							class="flex min-h-12 min-w-0 flex-1 items-center gap-2 rounded-field text-left sm:gap-3"
							aria-label={m.area_edit({ name: area.name })}
							aria-describedby={'colour-' + area.id}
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
							<AreaIcon {area} size="1.5rem" />
							<span class="min-w-0 wrap-anywhere">
								<span class="font-semibold">{area.name}</span>
								<PencilSimpleIcon
									weight="bold"
									class="inline text-ink-soft max-[22rem]:hidden"
									aria-hidden="true"
								/>
								<span id={'colour-' + area.id} class="block text-caption text-ink-soft">
									{colours[area.color]()}
								</span>
							</span>
						</button>
						<button
							type="button"
							class="icon-button size-11 min-h-11"
							aria-label={m.area_up({ name: area.name })}
							aria-disabled={action.pending || index === 0}
							onclick={() => move(area.id, index - 1)}
						>
							<CaretUpIcon weight="bold" size="1.125rem" aria-hidden="true" />
						</button>
						<button
							type="button"
							class="icon-button size-11 min-h-11"
							aria-label={m.area_down({ name: area.name })}
							aria-disabled={action.pending || index === active.length - 1}
							onclick={() => move(area.id, index + 1)}
						>
							<CaretDownIcon weight="bold" size="1.125rem" aria-hidden="true" />
						</button>
					</li>
				{:else}
					<li>{m.area_empty()}</li>
				{/each}
			</ol>
			<details>
				<summary class="min-h-12 rounded-field py-3 font-semibold">
					{m.area_archived()} ({archive.length})
				</summary>
				<ul>
					{#each archive as area (area.id)}
						<li class="flex flex-wrap items-center justify-between gap-2 py-1">
							<span id={'archived-' + area.id} class="min-w-0">
								<AreaLabel {area} />
								<span class="ml-7 block text-caption text-ink-soft">{colours[area.color]()}</span>
							</span>
							<button
								type="button"
								class="button"
								aria-describedby={'archived-' + area.id}
								aria-disabled={action.pending}
								onclick={() => setArchived(area, false)}
							>
								{m.area_restore()}
							</button>
						</li>
					{:else}
						<li class="text-caption text-ink-soft">{m.area_archive_empty()}</li>
					{/each}
				</ul>
			</details>
		{/snippet}
	</Loadable>
	<p role="status" class="text-caption">{notice}</p>
	<p role="alert" class="text-destructive">
		{!editing && action.error ? settingsError(action.error) : ''}
	</p>

	<Dialog
		bind:open={editing}
		title={original ? m.area_edit({ name: original.name }) : m.area_add()}
	>
		{#snippet children(close: () => void)}
			<form onsubmit={save} class="grid gap-3 wrap-anywhere">
				<fieldset disabled={action.pending} class="grid min-w-0 gap-3">
					<label class="grid gap-1 text-caption">
						{m.area_name()}
						<input type="text" required class="field" data-autofocus bind:value={draft.form.name} />
					</label>
					<label class="grid gap-1 text-caption">
						{m.area_color()}
						<select class="field" bind:value={draft.form.color}>
							{#each Object.entries(colours) as [value, label] (value)}
								<option {value}>{label()}</option>
							{/each}
						</select>
					</label>
					<label class="grid gap-1 text-caption">
						{m.area_icon()}
						<select class="field" bind:value={draft.form.icon}>
							{#each Object.entries(icons) as [value, label] (value)}
								<option {value}>{label()}</option>
							{/each}
						</select>
					</label>
				</fieldset>
				<AreaLabel area={{ ...draft.form, name: draft.form.name.trim() || m.area_name() }} />
				<p role="alert" class="text-destructive">
					{action.error ? settingsError(action.error) : ''}
				</p>
				<div class="flex flex-wrap gap-2">
					<button type="submit" class="button button-solid" aria-disabled={action.pending}>
						{action.pending ? m.saving() : m.area_save()}
					</button>
					<button
						type="button"
						class="button"
						onclick={() => {
							discard();
							close();
						}}
					>
						{m.area_cancel()}
					</button>
					{#if original}
						{const area = $derived(original)}
						<button
							type="button"
							class="button button-quiet"
							aria-disabled={action.pending}
							onclick={() => setArchived(area, true)}
						>
							{m.area_archive()}
						</button>
					{/if}
				</div>
			</form>
		{/snippet}
	</Dialog>
</section>

<style>
	.target {
		outline: 2px solid var(--color-focus-ring);
	}
</style>

<script lang="ts">
	import ArrowLeftIcon from 'phosphor-svelte/lib/ArrowLeftIcon';
	import ArrowRightIcon from 'phosphor-svelte/lib/ArrowRightIcon';
	import { resolve } from '$app/paths';
	import {
		createVisionItem,
		listVisionItems,
		patchVisionItem,
		reorderVisionItems,
		type VisionItem
	} from '#lib/api/manifesting.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { choosableAreas, listAllAreas } from '#lib/goals/areas.js';
	import { moved } from '#lib/goals/form.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import { emptyVisionForm, isTouched, newVisionItem } from '#lib/vision/form.js';
	import Archive from './Archive.svelte';
	import VisionError from './VisionError.svelte';
	import VisionFields from './VisionFields.svelte';
	import VisionTile from './VisionTile.svelte';

	let { adding = $bindable(false) }: { adding?: boolean } = $props();

	const list = useResource(async (signal) => {
		const [{ items }, areas] = await Promise.all([
			listVisionItems({}, { signal }),
			listAllAreas({ signal })
		]);
		return { items, areas };
	});

	const action = new Action();
	const orderAction = new Action();
	let ordering = $state(false);
	let announcement = $state('');
	// Outside the dialog, so that closing it does not lose what was typed.
	let form = $state(emptyVisionForm());
	guardUnsaved(() => isTouched(form, emptyVisionForm()));

	async function add(event: SubmitEvent) {
		event.preventDefault();
		await action.run(
			() => createVisionItem(newVisionItem(form)),
			(added) => {
				if (list.data) list.data = { ...list.data, items: [...list.data.items, added] };
				form = emptyVisionForm();
				adding = false;
				toast.show({ text: m.vision_added({ title: added.title }) });
			}
		);
	}

	async function move({ id, title }: VisionItem, places: number) {
		const items = list.data?.items ?? [];
		const ids = items.map((item) => item.id);
		const order = moved(ids, id, places);
		if (order.join() === ids.join()) return;
		announcement = '';
		await orderAction.run(
			() => reorderVisionItems(order),
			() => {
				if (list.data) {
					const place = (item: VisionItem) => order.indexOf(item.id);
					const sorted = list.data.items.toSorted((one, other) => place(one) - place(other));
					list.data = { ...list.data, items: sorted };
				}
				const position = order.indexOf(id) + 1;
				announcement = m.vision_moved({ title, position, total: order.length });
			}
		);
	}
</script>

{#snippet moveButton(item: VisionItem, places: number, label: string, atEnd: boolean)}
	<button
		type="button"
		class="icon-button"
		aria-disabled={orderAction.pending || atEnd}
		aria-label={label}
		onclick={() => void move(item, places)}
	>
		{#if places < 0}
			<ArrowLeftIcon weight="bold" size="1.25rem" aria-hidden="true" />
		{:else}
			<ArrowRightIcon weight="bold" size="1.25rem" aria-hidden="true" />
		{/if}
	</button>
{/snippet}

<p role="status" class="sr-only">{announcement}</p>
<Loadable resource={list}>
	{#snippet children({ items, areas }: Loaded<typeof list>)}
		{#if items.length === 0}
			<div class="card">
				<EmptyState text={m.vision_empty()}>
					<button type="button" class="button" onclick={() => (adding = true)}>
						{m.vision_add()}
					</button>
				</EmptyState>
			</div>
		{:else}
			{#if items.length > 1}
				<div class="mb-3 flex flex-wrap items-center gap-x-3 gap-y-1">
					<button
						type="button"
						class={ordering ? 'button' : 'button-quiet -ml-3'}
						onclick={() => (ordering = !ordering)}
					>
						{ordering ? m.vision_order_done() : m.vision_order()}
					</button>
					{#if ordering}<p class="text-ink-soft">{m.vision_order_hint()}</p>{/if}
				</div>
			{/if}
			<VisionError error={orderAction.error} />
			<ul class="grid grid-cols-2 gap-3.5 md:grid-cols-4" aria-busy={list.loading}>
				{#each items as item, index (item.id)}
					{#snippet order()}
						{const { title } = $derived(item)}
						{@render moveButton(item, -1, m.vision_earlier({ title }), index === 0)}
						{@render moveButton(item, 1, m.vision_later({ title }), index === items.length - 1)}
					{/snippet}
					<VisionTile
						{item}
						area={areas.find(({ id }) => id === item.areaId)}
						first={index === 0}
						order={ordering && items.length > 1 ? order : undefined}
					/>
				{/each}
			</ul>
		{/if}
	{/snippet}
</Loadable>

<Archive
	load={async (signal: AbortSignal) =>
		(await listVisionItems({ archived: true }, { signal })).items}
	restore={(id: string) => patchVisionItem(id, { archived: false })}
	name={({ title }: VisionItem) => title}
>
	{#snippet row(item: VisionItem)}
		<a
			class="flex min-h-11 items-center text-task underline-offset-4 pointer-fine:hover:underline"
			href={resolve('/(app)/vision/board/[id]', { id: item.id })}
		>
			{item.title}
		</a>
	{/snippet}
</Archive>

<Dialog bind:open={adding} title={m.vision_add_title()}>
	<form onsubmit={add}>
		<fieldset disabled={action.pending} class="min-w-0" data-autofocus>
			<VisionFields bind:form areas={choosableAreas(list.data?.areas ?? [], '')} />
		</fieldset>
		<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
			{action.pending ? m.saving() : m.vision_add()}
		</button>
		<VisionError error={action.error} />
	</form>
</Dialog>

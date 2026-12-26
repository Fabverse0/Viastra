<script lang="ts">
	import { getLinks } from '#lib/api/links.js';
	import { getVisionItem, patchVisionItem, type VisionItem } from '#lib/api/manifesting.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import NoteLinks from '#lib/components/notes/NoteLinks.svelte';
	import AreaLabel from '#lib/components/ui/AreaLabel.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { listAllAreas } from '#lib/goals/areas.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import Markdown from '#lib/markdown/Markdown.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import Picture from './Picture.svelte';
	import VisionEditor from './VisionEditor.svelte';
	import VisionError from './VisionError.svelte';

	let { id }: { id: string } = $props();

	const detail = useResource(async (signal) => {
		const [item, areas] = await Promise.all([
			getVisionItem(id, { signal }),
			listAllAreas({ signal })
		]);
		return { item, areas };
	});
	const links = useResource((signal) => getLinks('vision_item', id, { signal }));
	const action = new Action();

	/** Shows the answer right away, because loading the item again may fail. */
	function accept(item: VisionItem) {
		if (detail.data) detail.data = { ...detail.data, item };
	}

	function restore() {
		void action.run(async () => accept(await patchVisionItem(id, { archived: false })));
	}
</script>

<PageHeader title={detail.data?.item.title ?? m.note_vision()}>
	{#snippet actions()}
		{#if detail.data}
			<VisionEditor item={detail.data.item} areas={detail.data.areas} {accept} />
		{/if}
	{/snippet}
</PageHeader>
<Loadable resource={detail}>
	{#snippet children({ item, areas }: Loaded<typeof detail>)}
		{const area = $derived(areas.find((one) => one.id === item.areaId))}
		{const pictured = $derived(item.imageUrl !== null)}
		{#if item.archivedAt !== null}
			<section class="card mb-3.5 flex flex-wrap items-center gap-3">
				<p class="flex-1">{m.vision_archived()}</p>
				<button type="button" class="button" aria-disabled={action.pending} onclick={restore}>
					{m.restore()}
				</button>
				<VisionError error={action.error} />
			</section>
		{/if}
		<div class={['grid items-start gap-3.5', pictured && 'md:grid-cols-12']}>
			{#if item.imageUrl !== null}
				<div class="aspect-4/3 overflow-hidden rounded-card md:col-span-7">
					<Picture src={item.imageUrl} whole />
				</div>
			{/if}
			<div class={['grid min-w-0 gap-3.5', pictured && 'md:col-span-5']}>
				{#if area || item.description.trim()}
					<section class="card">
						<h2 class="sr-only">{m.vision_description_heading()}</h2>
						{#if area}
							<div class={item.description.trim() ? 'mb-3' : ''}>
								<AreaLabel area={{ ...area, name: areaLabel(area) }} />
							</div>
						{/if}
						{#if item.description.trim()}<Markdown source={item.description} />{/if}
					</section>
				{/if}
				<Loadable resource={links}>
					{#snippet children(data: Loaded<typeof links>)}
						<NoteLinks {data} outgoing={false} />
					{/snippet}
				</Loadable>
			</div>
		</div>
	{/snippet}
</Loadable>

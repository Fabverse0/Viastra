<script lang="ts">
	import { resolve } from '$app/paths';
	import Loadable from '#lib/components/Loadable.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import Markdown from '#lib/markdown/Markdown.svelte';
	import NoteLinks from '#lib/components/notes/NoteLinks.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { detail } from '#lib/timeline/detail.js';
	let { type, id }: { type: string; id: string } = $props();
	const resource = useResource((signal) => detail(type, id, signal));
</script>

<Loadable {resource}>
	{#snippet children(item: Loaded<typeof resource>)}
		<PageHeader title={item.title} />
		<div class="grid grid-cols-[minmax(0,1fr)] items-start gap-3.5 lg:grid-cols-12">
			<section class="card lg:col-span-7">
				<h2 class="mb-3 text-heading">{item.subtitle}</h2>
				{#if item.archived}<span class="chip">{m.tasks_archived()}</span>{/if}
				<Markdown source={item.body} targets={item.links.links.items} />
				{#if item.goalId}
					<a class="button mt-4" href={resolve('/(app)/goals/[id]', { id: item.goalId })}>
						{m.timeline_open_goal()}
					</a>
				{/if}
			</section>
			<div class="min-w-0 lg:col-span-5">
				<NoteLinks data={item.links} outgoing={item.ref.type === 'review'} />
			</div>
		</div>
	{/snippet}
</Loadable>

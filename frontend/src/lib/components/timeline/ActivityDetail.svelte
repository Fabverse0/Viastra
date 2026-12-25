<script lang="ts">
	import { resolve } from '$app/paths';
	import Loadable from '#lib/components/Loadable.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import Markdown from '#lib/markdown/Markdown.svelte';
	import NoteLinks from '#lib/components/notes/NoteLinks.svelte';
	import { focusAfterRetry } from '#lib/notes/focus.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { detail } from '#lib/timeline/detail.js';
	let { type, id }: { type: string; id: string } = $props();
	const resource = useResource((signal) => detail(type, id, signal));
</script>

<div tabindex="-1" {@attach focusAfterRetry(resource)}>
	<Loadable {resource}>
		{#snippet children(item: Loaded<typeof resource>)}
			<PageHeader title={item.title} />
			<section class="card">
				<h2 class="text-heading mb-3">{item.subtitle}</h2>
				{#if item.archived}<span class="chip">{m.tasks_archived()}</span>{/if}
				<Markdown source={item.body} targets={item.links.links.items} />
				{#if item.goalId}
					<a class="button mt-4" href={resolve('/(app)/goals/[id]', { id: item.goalId })}>
						{m.timeline_open_goal()}
					</a>
				{:else if item.milestone}
					<a class="button mt-4" href={resolve('/(app)/goals')}>{m.nav_goals()}</a>
				{/if}
			</section>
			<div class="mt-3.5">
				<NoteLinks data={item.links} outgoing={item.ref.type === 'review'} />
			</div>
		{/snippet}
	</Loadable>
</div>

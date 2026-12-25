<script lang="ts">
	import { getNote, type Note } from '#lib/api/notes.js';
	import { getLinks } from '#lib/api/links.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import NoteEditor from './NoteEditor.svelte';
	import NoteLinks from './NoteLinks.svelte';
	let { id }: { id: string } = $props();
	const detail = useResource((signal) => getNote(id, { signal }));
	const links = useResource((signal) => getLinks('note', id, { signal }));
	function accept(note: Note) {
		detail.stop();
		detail.data = note;
	}
</script>

<Loadable resource={detail}>
	{#snippet children(note: Note)}
		<div class="grid grid-cols-[minmax(0,1fr)] items-start gap-3.5 xl:grid-cols-12">
			<div class="min-w-0 xl:col-span-8">
				<NoteEditor {note} {accept} targets={links.data?.links.items} />
			</div>
			<div class="min-w-0 xl:col-span-4">
				<Loadable resource={links}>
					{#snippet children(data: Loaded<typeof links>)}
						<NoteLinks {data} />
					{/snippet}
				</Loadable>
			</div>
		</div>
	{/snippet}
</Loadable>

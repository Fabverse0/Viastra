<script lang="ts">
	import { getNote, type Note } from '#lib/api/notes.js';
	import { getLinks } from '#lib/api/links.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { focusAfterRetry } from '#lib/notes/focus.svelte.js';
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

<div tabindex="-1" {@attach focusAfterRetry(detail)}>
	<Loadable resource={detail}>
		{#snippet children(note: Note)}
			<NoteEditor {note} {accept} targets={links.data?.links.items} />
			<div tabindex="-1" {@attach focusAfterRetry(links)}>
				<Loadable resource={links}>
					{#snippet children(data: Loaded<typeof links>)}
						<NoteLinks {data} />
					{/snippet}
				</Loadable>
			</div>
		{/snippet}
	</Loadable>
</div>

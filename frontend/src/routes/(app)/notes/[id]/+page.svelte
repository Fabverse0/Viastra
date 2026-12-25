<script lang="ts">
	import { resolve } from '$app/paths';
	import NoteDetail from '#lib/components/notes/NoteDetail.svelte';
	import NoteEditor from '#lib/components/notes/NoteEditor.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { params }: PageProps = $props();
</script>

<div class="mx-auto max-w-6xl">
	<a
		class="inline-flex min-h-12 items-center underline underline-offset-4"
		href={resolve('/(app)/notes')}
	>
		{m.note_back()}
	</a>
	{#key params.id}
		{#if params.id === 'new'}
			<NoteEditor />
		{:else}
			<NoteDetail id={params.id} />
		{/if}
	{/key}
</div>

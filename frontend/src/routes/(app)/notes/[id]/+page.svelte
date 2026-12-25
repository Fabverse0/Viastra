<script lang="ts">
	import { resolve } from '$app/paths';
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import NoteDetail from '#lib/components/notes/NoteDetail.svelte';
	import NoteEditor from '#lib/components/notes/NoteEditor.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { params }: PageProps = $props();
</script>

<a class="button-quiet mb-1 -ml-3" href={resolve('/(app)/notes')}>
	<CaretLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
	{m.note_back()}
</a>
{#key params.id}
	{#if params.id === 'new'}
		<div class="xl:w-2/3"><NoteEditor /></div>
	{:else}
		<NoteDetail id={params.id} />
	{/if}
{/key}

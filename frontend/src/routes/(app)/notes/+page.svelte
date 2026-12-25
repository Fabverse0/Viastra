<script lang="ts">
	import { resolve } from '$app/paths';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import NoteList from '#lib/components/notes/NoteList.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
	let archived = $state(false);
	let query = $state('');
	const q = $derived(query.trim());
	function clear() {
		query = '';
		document.getElementById('notes-query')?.focus();
	}
</script>

<div class="mx-auto max-w-5xl">
	<PageHeader title={m.nav_notes()}>
		{#snippet actions()}
			<a class="button-solid" href={resolve('/(app)/notes/[id]', { id: 'new' })}>
				<PlusIcon weight="bold" aria-hidden="true" />
				{m.note_new()}
			</a>
		{/snippet}
		{#snippet tabs()}
			<Tabs
				items={[
					{ value: 'active', label: m.note_active() },
					{ value: 'archived', label: m.tasks_archived() }
				]}
				value={archived ? 'archived' : 'active'}
				label={m.note_filter()}
				onchange={(value) => (archived = value === 'archived')}
			/>
		{/snippet}
	</PageHeader>
	<input
		type="search"
		class="field mb-3.5"
		id="notes-query"
		aria-label={m.note_search()}
		placeholder={m.note_search()}
		bind:value={query}
	/>
	{#key JSON.stringify([q, archived])}
		<NoteList
			timeZone={data.user.timeZone}
			{archived}
			{q}
			{clear}
			showActive={() => (archived = false)}
		/>
	{/key}
</div>

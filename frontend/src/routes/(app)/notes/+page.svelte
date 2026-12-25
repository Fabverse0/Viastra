<script lang="ts">
	import { resolve } from '$app/paths';
	import PageTitle from '#lib/components/PageTitle.svelte';
	import NoteList from '#lib/components/notes/NoteList.svelte';
	import { m } from '#lib/paraglide/messages.js';
	let archived = $state(false);
	let query = $state('');
	const q = $derived(query.trim());
	function clear() {
		query = '';
		document.getElementById('notes-query')?.focus();
	}
</script>

<div class="mx-auto max-w-5xl">
	<div class="mb-5 flex flex-wrap items-center justify-between gap-3">
		<PageTitle title={m.nav_notes()} />
		<a class="button button-solid" href={resolve('/(app)/notes/[id]', { id: 'new' })}>
			{m.note_new()}
		</a>
	</div>
	<div class="mb-5 flex flex-wrap items-center gap-3">
		<input
			type="search"
			class="field min-w-0 flex-[1_1_20rem]"
			id="notes-query"
			aria-label={m.note_search()}
			placeholder={m.note_search()}
			bind:value={query}
		/>
		<div role="group" aria-label={m.note_filter()} class="flex gap-1">
			<button
				class={['button', { 'button-solid': !archived }]}
				aria-pressed={!archived}
				onclick={() => (archived = false)}
			>
				{m.note_active()}
			</button>
			<button
				class={['button', { 'button-solid': archived }]}
				aria-pressed={archived}
				onclick={() => (archived = true)}
			>
				{m.tasks_archived()}
			</button>
		</div>
	</div>
	{#key JSON.stringify([q, archived])}
		<NoteList {archived} {q} {clear} showActive={() => (archived = false)} />
	{/key}
</div>

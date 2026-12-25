<script lang="ts">
	import { onDestroy, tick } from 'svelte';
	import MagnifyingGlassIcon from 'phosphor-svelte/lib/MagnifyingGlassIcon';
	import { ApiError } from '#lib/api/client.js';
	import { search } from '#lib/api/search.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import type { Attention } from '#lib/components/shell/attention.js';
	import { useResource, type Resource } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { attentionEntries, searchable, searchEntry, type Entry } from './entries.js';

	let { attention, close }: { attention: Resource<Attention>; close: () => void } = $props();

	const WAIT_MS = 200;

	const id = $props.id();
	let typed = $state('');
	/** What is searched for, a moment after the last key. */
	let query = $state('');
	let active = $state(0);
	let timer: ReturnType<typeof setTimeout> | undefined;
	onDestroy(() => clearTimeout(timer));

	const wanted = $derived(typed.trim());
	const found = useResource(async (signal) => {
		const q = query;
		if (!q) return { q, entries: [], hasMore: false };
		const { results, hasMore } = await search({ q, types: [...searchable] }, { signal }).catch(
			(error: unknown) => {
				// Text without a single letter or number has nothing to search for.
				if (error instanceof ApiError && error.code === 'invalid_query') {
					return { results: [], hasMore: false };
				}
				throw error;
			}
		);
		return { q, entries: results.map(searchEntry).filter((one) => one !== undefined), hasMore };
	});
	const ready = $derived(found.data?.q === wanted);
	const entries = $derived.by((): Entry[] => {
		if (wanted === '') return attention.data ? attentionEntries(attention.data) : [];
		return found.data?.entries ?? [];
	});
	const chosen = $derived(Math.min(active, entries.length - 1));
	const optionId = (index: number) => `${id}-${index}`;

	const status = $derived.by(() => {
		if (wanted === '') {
			if (!attention.data) return attention.error === undefined ? m.loading() : '';
			return entries.length === 0 ? m.shell_nothing() : '';
		}
		if (!ready) return found.error === undefined ? m.search_pending() : '';
		if (entries.length === 0) return m.search_none({ query: wanted });
		return found.data?.hasMore ? m.search_more() : m.search_count({ count: entries.length });
	});

	function searchNow() {
		clearTimeout(timer);
		query = wanted;
	}

	function type() {
		active = 0;
		clearTimeout(timer);
		timer = setTimeout(searchNow, wanted === '' ? 0 : WAIT_MS);
	}

	async function move(step: number) {
		if (entries.length === 0) return;
		active = (chosen + step + entries.length) % entries.length;
		await tick();
		document.getElementById(optionId(active))?.scrollIntoView({ block: 'nearest' });
	}

	function handleKey(event: KeyboardEvent) {
		if (event.isComposing) return;
		if (event.key === 'ArrowDown') void move(1);
		else if (event.key === 'ArrowUp') void move(-1);
		else if (event.key === 'Enter') {
			// The list may still be about an earlier text, so it is not opened by accident.
			if (wanted !== '' && !ready) searchNow();
			else document.getElementById(optionId(chosen))?.click();
		} else return;
		event.preventDefault();
	}
</script>

<div class="row">
	<MagnifyingGlassIcon weight="bold" size="1.4375rem" class="shrink-0" aria-hidden="true" />
	<input
		type="search"
		data-autofocus
		role="combobox"
		aria-label={m.search_label()}
		aria-expanded={entries.length > 0}
		aria-controls="{id}-list"
		aria-autocomplete="list"
		aria-activedescendant={entries.length > 0 ? optionId(chosen) : undefined}
		placeholder={m.search_placeholder()}
		autocomplete="off"
		autocapitalize="none"
		spellcheck="false"
		enterkeyhint="search"
		maxlength="200"
		bind:value={typed}
		oninput={type}
		onkeydown={handleKey}
	/>
	<button type="button" class="button-quiet" onclick={close}>{m.ui_close()}</button>
</div>

<div class="results" aria-busy={wanted !== '' && !ready}>
	{#if wanted === '' && entries.length > 0}
		<p class="px-3 pt-3 pb-1 text-caption text-ink-soft">{m.shell_attention()}</p>
	{/if}
	<div role="listbox" id="{id}-list" aria-label={m.search_results()}>
		{#each entries as entry, index (entry.key)}
			<!-- The addresses were resolved when the entries were made. -->
			<!-- eslint-disable svelte/no-navigation-without-resolve -->
			<a
				id={optionId(index)}
				role="option"
				tabindex="-1"
				aria-selected={index === chosen}
				href={entry.href}
				onclick={close}
				onpointermove={() => (active = index)}
			>
				<entry.icon weight="bold" size="1.25rem" class="mt-0.5 shrink-0" aria-hidden="true" />
				<span class="min-w-0">
					<span class="block leading-snug font-semibold wrap-anywhere">{entry.title}</span>
					<span class={['detail', entry.late && 'text-late']}>{entry.detail}</span>
				</span>
			</a>
			<!-- eslint-enable svelte/no-navigation-without-resolve -->
		{/each}
	</div>
	<p role="status" class={['px-3 wrap-anywhere text-ink-soft', status && 'py-3']}>{status}</p>
	<div class="px-3">
		{#if wanted === ''}
			<ErrorNote
				error={attention.error}
				stale={attention.data !== undefined}
				onretry={() => void attention.reload()}
			/>
		{:else}
			<ErrorNote error={found.error} onretry={() => void found.reload()} />
		{/if}
	</div>
</div>

<style>
	.row {
		display: flex;
		flex: none;
		align-items: center;
		gap: 0.5rem;
		padding: 0.75rem 0.5rem 0.75rem 1.25rem;
		border-bottom: 1px solid var(--color-hairline);
	}
	input {
		flex: 1;
		min-width: 0;
		height: 3rem;
		padding-inline: 0.625rem;
		border-radius: var(--radius-field);
		background: none;
		font-size: 1rem;
		font-weight: 550;
	}
	input::placeholder {
		color: var(--color-ink-faint);
		opacity: 1;
	}
	input::-webkit-search-cancel-button {
		display: none;
	}
	input:focus-visible {
		outline-offset: -2px;
	}
	.results {
		flex: 1;
		min-height: 0;
		padding: 0.375rem 0.625rem 0.875rem;
		overflow-y: auto;
		overscroll-behavior: contain;
	}
	a {
		display: flex;
		align-items: flex-start;
		gap: 0.75rem;
		min-height: 3.5rem;
		padding: 0.5625rem 0.75rem;
		border-radius: var(--radius-block);
	}
	a[aria-selected='true'] {
		background: #11111114;
	}
	.detail {
		display: block;
		margin-top: 1px;
		font-size: 0.875rem;
		line-height: 1.4;
		overflow-wrap: anywhere;
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow: hidden;
	}
	.detail:not(:global(.text-late)) {
		color: var(--color-ink-soft);
	}
	@media (width >= 48rem) {
		input {
			font-size: 1.125rem;
		}
		.results {
			max-height: 26rem;
		}
	}
</style>

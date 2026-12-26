<script lang="ts">
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import { SvelteSet } from 'svelte/reactivity';
	import { afterNavigate, goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import SectionTabs from '#lib/components/shell/SectionTabs.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import Affirmations from '#lib/components/vision/Affirmations.svelte';
	import Board from '#lib/components/vision/Board.svelte';
	import Wishlist from '#lib/components/vision/Wishlist.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	const views = {
		wishlist: { label: m.nav_wishlist, add: m.wish_add },
		board: { label: m.nav_vision_board, add: m.vision_add },
		affirmations: { label: m.nav_affirmations, add: m.affirmation_add }
	};
	type View = keyof typeof views;

	// The tab lives in the address, so that going back from an item keeps it.
	const view = $derived.by((): View => {
		const name = page.url.searchParams.get('view') ?? '';
		return Object.hasOwn(views, name) ? (name as View) : 'wishlist';
	});
	/** A tab stays after a visit, because it may hold text that is not saved yet. */
	const visited = new SvelteSet<View>();
	afterNavigate(() => {
		visited.add(view);
	});
	const adding = $state<Record<View, boolean>>({
		wishlist: false,
		board: false,
		affirmations: false
	});

	function show(name: View) {
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/vision')}?view=${name}`, { replace: true, reset: false });
	}
</script>

<PageHeader title={m.nav_vision()}>
	{#snippet actions()}
		<button type="button" class="button-solid" onclick={() => (adding[view] = true)}>
			<PlusIcon weight="bold" size="1.125rem" aria-hidden="true" />
			{views[view].add()}
		</button>
	{/snippet}
	{#snippet tabs()}
		<div class="flex flex-col items-start gap-3">
			<SectionTabs section="goals" value="vision" />
			<Tabs
				items={Object.entries(views).map(([value, { label }]) => ({
					value: value as View,
					label: label()
				}))}
				value={view}
				label={m.vision_choose()}
				size="small"
				onchange={show}
			/>
		</div>
	{/snippet}
</PageHeader>

{#if view === 'wishlist' || visited.has('wishlist')}
	<div hidden={view !== 'wishlist'}>
		<Wishlist bind:adding={adding.wishlist} timeZone={data.user.timeZone} />
	</div>
{/if}
{#if view === 'board' || visited.has('board')}
	<div hidden={view !== 'board'}><Board bind:adding={adding.board} /></div>
{/if}
{#if view === 'affirmations' || visited.has('affirmations')}
	<div hidden={view !== 'affirmations'}>
		<Affirmations bind:adding={adding.affirmations} />
	</div>
{/if}

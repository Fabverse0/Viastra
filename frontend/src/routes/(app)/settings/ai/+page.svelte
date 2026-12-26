<script lang="ts">
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { listAiProposals } from '#lib/api/ai.js';
	import ActivityLog from '#lib/components/ai/ActivityLog.svelte';
	import ProposalList from '#lib/components/ai/ProposalList.svelte';
	import TokenList from '#lib/components/ai/TokenList.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { useResource } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';

	const views = ['tokens', 'proposals', 'activity'] as const;
	type View = (typeof views)[number];
	const view = $derived<View>(
		views.find((one) => one === page.url.searchParams.get('view')) ?? 'tokens'
	);
	// Only for the number on the tab. The list below says so itself when loading fails.
	const waiting = useResource((signal) => listAiProposals({ limit: 20 }, { signal }));

	function show(next: View) {
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/settings/ai')}?view=${next}`, { replace: true, reset: false });
	}
</script>

<a class="button-quiet mb-1 -ml-3" href={resolve('/(app)/settings')}>
	<CaretLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
	{m.ai_back()}
</a>
<PageHeader title={m.ai_title()}>
	{#snippet tabs()}
		<Tabs
			items={[
				{ value: 'tokens', label: m.ai_view_tokens() },
				{
					value: 'proposals',
					label: m.ai_view_proposals(),
					count: waiting.data?.proposals.length
				},
				{ value: 'activity', label: m.ai_view_activity() }
			]}
			value={view}
			label={m.ai_views()}
			onchange={show}
		/>
	{/snippet}
</PageHeader>

{#if view === 'tokens'}
	<TokenList />
{:else if view === 'proposals'}
	<ProposalList />
{:else}
	<ActivityLog />
{/if}

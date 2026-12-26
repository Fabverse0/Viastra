<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { statusLabels } from '#lib/ai/labels.js';
	import { listAiProposals, type AiProposal, type AiProposalStatus } from '#lib/api/ai.js';
	import PagedList from '#lib/components/PagedList.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import ProposalCard from './ProposalCard.svelte';

	const id = $props.id();
	const statuses = Object.keys(statusLabels) as AiProposalStatus[];
	const status = $derived(
		statuses.find((one) => one === page.url.searchParams.get('status')) ?? 'pending'
	);

	async function load(cursor: string | undefined, signal: AbortSignal) {
		const { proposals, nextCursor } = await listAiProposals(
			{ status, limit: 20, cursor },
			{ signal }
		);
		return { items: proposals, nextCursor };
	}

	function show(next: string) {
		const path = resolve('/(app)/settings/ai');
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${path}?view=proposals&status=${next}`, { replace: true, reset: false });
	}
</script>

<section class="max-w-3xl">
	<h2 class="sr-only">{m.ai_proposals()}</h2>
	<p class="mb-3 max-w-prose text-ink-soft">{m.ai_proposals_text()}</p>
	<label class="mb-4 block text-sm font-semibold md:max-w-72" for="{id}-status">
		{m.ai_proposals_show()}
		<select
			id="{id}-status"
			class="field mt-1"
			value={status}
			onchange={(event) => show(event.currentTarget.value)}
		>
			{#each statuses as value (value)}<option {value}>{statusLabels[value]()}</option>{/each}
		</select>
	</label>
	{#key status}
		<PagedList
			{load}
			empty={status === 'pending' ? m.ai_proposals_empty() : m.ai_proposals_empty_decided()}
		>
			{#snippet row(proposal: AiProposal)}<ProposalCard {proposal} />{/snippet}
		</PagedList>
	{/key}
</section>

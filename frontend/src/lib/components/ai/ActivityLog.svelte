<script lang="ts">
	import { kindLabels, outcomeLabels, toolLabels } from '#lib/ai/labels.js';
	import { listAiActivity, listAiTokens, type AiActivity } from '#lib/api/ai.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import PagedList from '#lib/components/PagedList.svelte';
	import { useResource } from '#lib/data/resource.svelte.js';
	import { formatMoment } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import Quoted from './Quoted.svelte';

	const id = $props.id();
	const tokens = useResource(async (signal) => (await listAiTokens({ signal })).tokens);
	let tokenId = $state('');

	function load(cursor: string | undefined, signal: AbortSignal) {
		return listAiActivity({ tokenId: tokenId || undefined, limit: 30, cursor }, { signal });
	}
</script>

{#snippet row({ tool, outcome, tokenName, createdAt, kinds, results }: AiActivity)}
	<li class="border-b border-hairline py-3.5 last:border-b-0">
		<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
			<h3 class="min-w-0 text-task">{toolLabels[tool]()}</h3>
			<span class={outcome === 'ok' ? 'text-caption text-ink-soft' : 'chip'}>
				{outcomeLabels[outcome]()}
			</span>
		</div>
		<dl class="mt-1.5 grid gap-x-5 gap-y-1.5 text-caption min-[26rem]:grid-cols-2">
			<div class="min-w-0">
				<dt class="inline text-ink-soft">{m.ai_activity_token()}:</dt>
				<dd class="inline"><Quoted text={tokenName} /></dd>
			</div>
			<div>
				<dt class="inline text-ink-soft">{m.ai_activity_when()}:</dt>
				<dd class="inline tabular-nums">{formatMoment(createdAt)}</dd>
			</div>
			{#if kinds.length > 0}
				<div class="min-w-0">
					<dt class="inline text-ink-soft">{m.ai_activity_kinds()}:</dt>
					<dd class="inline">{kinds.map((kind) => kindLabels[kind].label()).join(', ')}</dd>
				</div>
			{/if}
			{#if outcome === 'ok'}
				<div>
					<dt class="inline text-ink-soft">{m.ai_activity_results()}:</dt>
					<dd class="inline tabular-nums">{results}</dd>
				</div>
			{/if}
		</dl>
	</li>
{/snippet}

<section class="card max-w-3xl">
	<h2 class="text-heading">{m.ai_activity()}</h2>
	<p class="mt-2 mb-3 max-w-prose text-caption text-ink-soft">{m.ai_activity_text()}</p>
	{#if tokens.error !== undefined}
		<ErrorNote error={tokens.error} stale={tokens.data !== undefined} onretry={tokens.reload} />
	{/if}
	{#if tokens.data && tokens.data.length > 1}
		<label class="mb-2 block text-sm font-semibold md:max-w-72" for="{id}-token">
			{m.ai_proposals_show()}
			<select id="{id}-token" class="field mt-1" bind:value={tokenId}>
				<option value="">{m.ai_activity_all()}</option>
				{#each tokens.data as token (token.id)}
					<option value={token.id}>“{token.name}”</option>
				{/each}
			</select>
		</label>
	{/if}
	{#key tokenId}<PagedList {load} {row} empty={m.ai_activity_empty()} />{/key}
</section>

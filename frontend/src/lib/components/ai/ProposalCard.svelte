<script lang="ts">
	import { tick } from 'svelte';
	import { aiErrorText } from '#lib/ai/errors.js';
	import { resultHref, statusLabels, typeLabels } from '#lib/ai/labels.js';
	import {
		acceptAiProposal,
		rejectAiProposal,
		undoAiProposal,
		type AiProposal
	} from '#lib/api/ai.js';
	import { ApiError } from '#lib/api/client.js';
	import { keepWhile } from '#lib/data/kept.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { formatDate, formatMoment } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import Quoted from './Quoted.svelte';

	let { proposal }: { proposal: AiProposal } = $props();

	const id = $props.id();
	const action = new Action();
	/** What was decided here. The card stays, although the list no longer holds it. */
	let answer = $state.raw<AiProposal>();
	let outcome = $state<HTMLElement>();
	const current = $derived(answer ?? proposal);
	const labels = $derived(typeLabels[current.type]);
	const href = $derived(resultHref(current));
	const outdated = $derived(
		action.error instanceof ApiError &&
			(action.error.code === 'already_decided' || action.error.code === 'not_accepted')
	);
	keepWhile(
		(() => proposal.id)(),
		() => answer !== undefined || action.error !== undefined || action.pending
	);

	function decide(send: typeof acceptAiProposal) {
		void action.run(
			() => send(current.id),
			(decided) => {
				answer = decided;

				// The buttons are gone, and this says what happened.
				void tick().then(() => outcome?.focus());
			}
		);
	}
	const outcomes = {
		accepted: m.ai_accepted,
		rejected: m.ai_rejected,
		undone: m.ai_undone
	};
</script>

{#snippet fact(label: string, value: string)}
	<div class="min-w-0">
		<dt class="text-caption text-ink-soft">{label}</dt>
		<dd class="wrap-anywhere">{value}</dd>
	</div>
{/snippet}

<li class="card mb-3.5 bg-paper-strong!">
	<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5">
		<h3 class="text-heading">{labels.title()}</h3>
		<span class="chip">{statusLabels[current.status]()}</span>
	</div>
	<dl class="mt-3 grid gap-x-5 gap-y-2.5 min-[26rem]:grid-cols-2">
		<div class="min-w-0">
			<dt class="text-caption text-ink-soft">{m.ai_sent_by()}</dt>
			<dd><Quoted text={current.tokenName} /></dd>
		</div>
		{@render fact(m.ai_sent_at(), formatMoment(current.createdAt))}
		{#if current.areaName !== null}{@render fact(m.ai_area(), current.areaName)}{/if}
		{#if current.date !== null}{@render fact(labels.date(), formatDate(current.date))}{/if}
		{#if current.decidedAt}
			{@render fact(m.ai_decided_at(), formatMoment(current.decidedAt))}
		{/if}
		{#if current.undoneAt}
			{@render fact(m.ai_undone_at(), formatMoment(current.undoneAt))}
		{/if}
	</dl>

	<!-- Plain text and in full. The border shows where the words of someone else begin and end. -->
	<div class="mt-4 rounded-block border-[1.5px] border-line bg-white p-4">
		<p class="text-caption font-semibold">{m.ai_written()}</p>
		<p class="mt-2.5 text-caption text-ink-soft">{m.ai_written_title()}</p>
		<p id="{id}-title" dir="auto" class="isolate wrap-anywhere whitespace-pre-wrap">
			{current.title}
		</p>
		<p class="mt-2.5 text-caption text-ink-soft">{m.ai_written_content()}</p>
		{#if current.content}
			<p dir="auto" class="isolate wrap-anywhere whitespace-pre-wrap">{current.content}</p>
		{:else}
			<p class="text-ink-soft">{m.ai_written_empty()}</p>
		{/if}
	</div>

	{#if answer && answer.status !== 'pending'}
		<p bind:this={outcome} tabindex="-1" class="mt-4 font-semibold">
			{outcomes[answer.status]()}
		</p>
	{/if}
	{#if outdated}
		<!-- Nothing can be done here any more. The message below says why. -->
	{:else if current.status === 'pending'}
		<div class="mt-4 flex flex-wrap gap-2.5">
			<button
				type="button"
				class="button-solid max-md:flex-auto"
				aria-disabled={action.pending}
				aria-describedby="{id}-title"
				onclick={() => decide(acceptAiProposal)}
			>
				{labels.accept()}
			</button>
			<button
				type="button"
				class="button max-md:flex-auto"
				aria-disabled={action.pending}
				aria-describedby="{id}-title"
				onclick={() => decide(rejectAiProposal)}
			>
				{m.ai_reject()}
			</button>
		</div>
	{:else if current.status === 'accepted'}
		<div class="mt-4 flex flex-wrap gap-2.5">
			{#if href}
				<!-- The address was resolved with the label. -->
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
				<a class="button" {href}>{labels.open()}</a>
			{/if}
			<button
				type="button"
				class="button"
				aria-disabled={action.pending}
				aria-describedby="{id}-undo"
				onclick={() => decide(undoAiProposal)}
			>
				{m.ui_undo()}
			</button>
		</div>
		<p id="{id}-undo" class="mt-2 text-caption text-ink-soft">{m.ai_undo_hint()}</p>
	{/if}
	<p role="alert" class="mt-3 text-late empty:hidden">
		{action.error === undefined ? '' : aiErrorText(action.error)}
	</p>
</li>

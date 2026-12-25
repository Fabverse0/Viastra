<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { listReviews, type Review } from '#lib/api/reviews.js';
	import OpenPeriod from '#lib/components/reviews/OpenPeriod.svelte';
	import ReviewFront from '#lib/components/reviews/ReviewFront.svelte';
	import PagedList from '#lib/components/PagedList.svelte';
	import SectionTabs from '#lib/components/shell/SectionTabs.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { watchDay } from '#lib/data/watch-day.js';
	import { currentDay } from '#lib/dates.js';
	import { plainText } from '#lib/markdown/plain.js';
	import { m } from '#lib/paraglide/messages.js';
	import { reviewState } from '#lib/reviews/form.js';
	import { kindLabels, stateLabels } from '#lib/reviews/labels.js';
	import { periodAt, periodTitle, readKind, reviewKinds } from '#lib/reviews/period.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	const kind = $derived(readKind(page.url.searchParams));
	let dayChange = $state(0);
	const today = $derived.by(() => {
		void dayChange;
		return currentDay(data.user.timeZone);
	});
	$effect(() =>
		watchDay(
			data.user.timeZone,
			() => today,
			() => dayChange++
		)
	);
	const current = $derived(periodAt(kind, today).from);
	let choosing = $state(false);

	type Row = Omit<Review, 'id'> & { id: string };

	async function load(cursor: string | undefined, signal: AbortSignal) {
		const { items, nextCursor } = await listReviews({ kind, limit: 12, cursor }, { signal });
		// The current one has its own card.
		const earlier = items.filter(({ periodStart }) => periodStart < current);
		return {
			items: earlier.map((review): Row => ({ ...review, id: review.periodStart })),
			nextCursor
		};
	}

	function show(next: string) {
		// The path is resolved; only the query string is added to it.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/reviews')}?kind=${next}`, { replace: true, reset: false });
	}
</script>

{#snippet row(review: Row)}
	{const state = $derived(reviewState(review))}
	<li class="border-b border-hairline last:border-b-0">
		<a
			class="group block py-3"
			href={resolve('/(app)/reviews/[kind]/[date]', { kind, date: review.periodStart })}
		>
			<span class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
				<span class="font-semibold underline-offset-4 pointer-fine:group-hover:underline">
					{periodTitle(kind, review.periodStart, today)}
				</span>
				{#if state !== 'done'}<span class="chip">{stateLabels[state]()}</span>{/if}
			</span>
			{#if review.content.trim()}
				<span class="mt-0.5 line-clamp-2 text-caption wrap-anywhere text-muted-foreground">
					{plainText(review.content)}
				</span>
			{/if}
			{#if review.nextFocus}
				<span class="mt-0.5 line-clamp-2 text-caption wrap-anywhere text-muted-foreground">
					{m.review_next_focus_is({ focus: review.nextFocus })}
				</span>
			{/if}
		</a>
	</li>
{/snippet}

<PageHeader title={m.nav_reviews()}>
	{#snippet tabs()}
		<!-- Below the round buttons in the corner, which would leave too little room for the tabs. -->
		<div class="flex flex-col items-start gap-3 max-md:clear-both">
			<SectionTabs section="timeline" value="reviews" />
			<Tabs
				items={reviewKinds.map((value) => ({ value, label: kindLabels[value]() }))}
				value={kind}
				label={m.review_kind()}
				size="small"
				onchange={show}
			/>
		</div>
	{/snippet}
</PageHeader>

<div class="grid grid-cols-[minmax(0,1fr)] items-start gap-3.5 lg:grid-cols-12">
	<div class="min-w-0 lg:col-span-5"><ReviewFront {kind} {today} /></div>
	<section class="card lg:col-span-7">
		<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
			<h2 class="text-heading">{m.review_earlier()}</h2>
			<button
				type="button"
				class="button-quiet -mr-3 max-md:-ml-3"
				onclick={() => (choosing = true)}
			>
				{m.review_open_other()}
			</button>
		</div>
		{#key `${kind} ${current}`}
			<PagedList {load} {row} empty={m.review_earlier_empty()} />
		{/key}
	</section>
</div>

<Dialog bind:open={choosing} title={m.review_open_other()}>
	<OpenPeriod {kind} {today} />
</Dialog>

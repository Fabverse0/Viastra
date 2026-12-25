<script lang="ts">
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import { resolve } from '$app/paths';
	import ReviewPeriod from '#lib/components/reviews/ReviewPeriod.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import { isDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { FIRST_DAY, isReviewKind, periodAt } from '#lib/reviews/period.js';
	import type { PageProps } from './$types';

	let { params, data }: PageProps = $props();

	// Every date in a period opens the same review, with the same draft.
	const period = $derived(
		isReviewKind(params.kind) && isDay(params.date) && params.date >= FIRST_DAY
			? { kind: params.kind, from: periodAt(params.kind, params.date).from }
			: undefined
	);
</script>

{#if period}
	<!-- The path is resolved; only the query string is added to it. -->
	<!-- eslint-disable svelte/no-navigation-without-resolve -->
	<a class="button-quiet mb-1 -ml-3" href={`${resolve('/(app)/reviews')}?kind=${period.kind}`}>
		<CaretLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
		{m.review_back()}
	</a>
	<!-- eslint-enable svelte/no-navigation-without-resolve -->
	{#key `${period.kind} ${period.from}`}
		<ReviewPeriod
			kind={period.kind}
			from={period.from}
			timeZone={data.user.timeZone}
			userId={data.user.id}
		/>
	{/key}
{:else}
	<PageHeader title={m.not_found_heading()} />
	<div class="card">
		<EmptyState text={m.review_invalid()}>
			<a class="button" href={resolve('/(app)/reviews')}>{m.review_back()}</a>
		</EmptyState>
	</div>
{/if}

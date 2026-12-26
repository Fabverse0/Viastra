<script lang="ts">
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import CaretRightIcon from 'phosphor-svelte/lib/CaretRightIcon';
	import { resolve } from '$app/paths';
	import { ApiError } from '#lib/api/client.js';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { getLinks } from '#lib/api/links.js';
	import { getReview, type ReviewDetail, type ReviewKind } from '#lib/api/reviews.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Loadable from '#lib/components/Loadable.svelte';
	import NoteLinks from '#lib/components/notes/NoteLinks.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { watchDay } from '#lib/data/watch-day.js';
	import { currentDay } from '#lib/dates.js';
	import { listAllAreas } from '#lib/goals/areas.js';
	import { reviewLabel } from '#lib/notes/targets.js';
	import { m } from '#lib/paraglide/messages.js';
	import { periodLabels } from '#lib/reviews/labels.js';
	import { FIRST_DAY, nearness, periodTitle, stepPeriod } from '#lib/reviews/period.js';
	import ReviewEditor from './ReviewEditor.svelte';
	import ReviewFacts from './ReviewFacts.svelte';
	import ReviewGoals from './ReviewGoals.svelte';
	import ReviewMonths from './ReviewMonths.svelte';
	import ReviewReached from './ReviewReached.svelte';
	import ReviewYearGoals from './ReviewYearGoals.svelte';

	let {
		kind,
		from,
		timeZone,
		userId
	}: {
		kind: ReviewKind;
		/** The first day of the period. */
		from: string;
		timeZone: string;
		userId: string;
	} = $props();

	const detail = useResource(async (signal) => {
		const [review, { date }, areas] = await Promise.all([
			getReview(kind, from, { signal }),
			getTodayLog({ signal }),
			// Only for the icons.
			listAllAreas({ signal }).catch(() => [])
		]);
		return { review, areas, today: date };
	});
	$effect(() =>
		watchDay(
			timeZone,
			() => detail.data?.today,
			() => void detail.reload()
		)
	);

	const labels = $derived(periodLabels[kind]);
	const today = $derived(detail.data?.today ?? currentDay(timeZone));
	const near = $derived(nearness(kind, from, today));
	const previous = $derived(from > FIRST_DAY ? stepPeriod(kind, from, -1).from : undefined);
	const next = $derived(
		near === 'past' || near === 'previous' ? stepPeriod(kind, from, 1).from : undefined
	);
	const title = $derived(periodTitle(kind, from, today));
	const isFuture = $derived(
		detail.error instanceof ApiError && detail.error.code === 'date_in_future'
	);

	const before = useResource(async (signal) =>
		previous ? (await getReview(kind, previous, { signal })).nextFocus : ''
	);
	const reviewId = $derived(detail.data?.review.id);
	const links = useResource(
		async (signal) => (reviewId ? await getLinks('review', reviewId, { signal }) : undefined),
		() => reviewId ?? ''
	);
	const hasLinks = $derived(
		!!links.data && links.data.links.items.length + links.data.backlinks.items.length > 0
	);

	function accept(review: ReviewDetail) {
		if (!detail.data) return;
		detail.stop();
		detail.data = { ...detail.data, review };
	}
	const addressOf = (date: string) => resolve('/(app)/reviews/[kind]/[date]', { kind, date });
</script>

{#snippet actions()}
	<nav aria-label={m.nav_reviews()} class="flex flex-wrap items-center gap-2">
		<!-- eslint-disable svelte/no-navigation-without-resolve -->
		{#if previous}
			<a
				class="icon-button"
				aria-label={m.review_previous({ period: periodTitle(kind, previous, today) })}
				href={addressOf(previous)}
			>
				<CaretLeftIcon weight="bold" size="1.25rem" aria-hidden="true" />
			</a>
		{/if}
		{#if next}
			<a
				class="icon-button"
				aria-label={m.review_next({ period: periodTitle(kind, next, today) })}
				href={addressOf(next)}
			>
				<CaretRightIcon weight="bold" size="1.25rem" aria-hidden="true" />
			</a>
		{/if}
		{#if detail.data}
			<a class="button lg:hidden" href="#writing">{m.review_jump()}</a>
		{/if}
		<!-- eslint-enable svelte/no-navigation-without-resolve -->
	</nav>
{/snippet}

<PageHeader
	{title}
	detail={near === 'current'
		? labels.current()
		: near === 'previous'
			? labels.previous()
			: reviewLabel(kind)}
	actions={isFuture ? undefined : actions}
/>

{#if isFuture && !detail.data}
	<div class="card">
		<EmptyState text={m.review_future()}>
			<a
				class="button"
				href={resolve('/(app)/reviews/[kind]/[date]', { kind, date: currentDay(timeZone) })}
			>
				{m.review_open_current()}
			</a>
		</EmptyState>
	</div>
{:else}
	<Loadable resource={detail}>
		{#snippet children({ review, areas, today }: Loaded<typeof detail>)}
			{const past = $derived(review.periodEnd < today)}
			{const { summary } = $derived(review)}
			<div class="grid grid-cols-[minmax(0,1fr)] items-start gap-3.5 lg:grid-cols-12">
				<div class="grid min-w-0 gap-3.5 lg:col-span-5">
					{#if before.error !== undefined && detail.error === undefined}
						<ErrorNote
							error={before.error}
							stale={before.data !== undefined}
							onretry={before.reload}
						/>
					{/if}
					{#if before.data}
						<section class="px-5 md:px-6">
							<h2 class="text-caption text-muted-foreground">
								{near === 'current' ? labels.focus() : m.review_focus_then()}
							</h2>
							<p class="mt-0.5 text-task wrap-anywhere">{before.data}</p>
						</section>
					{/if}
					<ReviewFacts {summary} running={!past} />
					<ReviewReached {summary} />
					{#if summary.year}
						<section class="card">
							<h2 class="text-heading">{m.review_year_goals({ year: from.slice(0, 4) })}</h2>
							{#if summary.year.goals.count === 0}
								<p class="mt-2 text-muted-foreground">{m.review_year_goals_empty()}</p>
							{/if}
							<ReviewYearGoals goals={summary.year.goals} {areas} {past} />
						</section>
						{#if summary.year.months.length > 0}
							<ReviewMonths months={summary.year.months} />
						{/if}
					{:else}
						<section class="card">
							<h2 class="text-heading">{m.review_goals()}</h2>
							{#if summary.areas.length > 0}
								{#if past}
									<p class="mt-1 text-caption text-muted-foreground">{m.review_goals_now()}</p>
								{/if}
								<ReviewGoals groups={summary.areas} {areas} />
							{:else}
								<EmptyState text={m.review_goals_empty()}>
									<a class="button" href={resolve('/(app)/goals')}>{m.review_goals_open()}</a>
								</EmptyState>
							{/if}
						</section>
					{/if}
				</div>
				<div class="grid min-w-0 gap-3.5 lg:col-span-7">
					<ReviewEditor {review} {userId} {today} targets={links.data?.links.items} {accept} />
					{#if summary.year}
						{const nextYear = $derived(stepPeriod(kind, from, 1).from.slice(0, 4))}
						<section class="card">
							<h2 class="text-heading">{m.review_year_goals({ year: nextYear })}</h2>
							{#if summary.year.nextGoals.count === 0}
								<EmptyState text={m.review_next_goals_empty({ year: nextYear })}>
									<a class="button" href={resolve('/(app)/goals')}>
										{m.review_next_goals_open()}
									</a>
								</EmptyState>
							{/if}
							<ReviewYearGoals goals={summary.year.nextGoals} {areas} past={false} />
						</section>
					{/if}
					{#if links.error !== undefined}<ErrorNote
							error={links.error}
							stale={!!links.data}
							onretry={links.reload}
						/>{/if}
					{#if hasLinks && links.data}<NoteLinks data={links.data} />{/if}
				</div>
			</div>
		{/snippet}
	</Loadable>
{/if}

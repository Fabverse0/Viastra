<script lang="ts">
	import { resolve } from '$app/paths';
	import { getReview, getReviewFocus, type ReviewKind } from '#lib/api/reviews.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { plainText } from '#lib/markdown/plain.js';
	import { m } from '#lib/paraglide/messages.js';
	import { reviewState, type ReviewState } from '#lib/reviews/form.js';
	import { periodLabels, stateLabels } from '#lib/reviews/labels.js';
	import { periodAt, periodTitle, stepPeriod } from '#lib/reviews/period.js';

	let { kind, today }: { kind: ReviewKind; today: string } = $props();

	const period = $derived(periodAt(kind, today));
	const labels = $derived(periodLabels[kind]);
	const current = useResource(
		async (signal) => {
			const part = ({ weekly: 'week', monthly: 'month', yearly: 'year' } as const)[kind];
			const [review, focus] = await Promise.all([
				getReview(kind, period.from, { signal }),
				getReviewFocus({ signal })
			]);
			return { review, focus: focus[part]?.focus };
		},
		() => `${kind} ${period.from}`
	);
	const openLabels: Record<ReviewState, () => string> = {
		empty: m.review_write,
		started: m.review_continue,
		done: m.review_read
	};
</script>

<section class="card bg-paper-strong! max-md:min-h-56 md:min-h-60">
	<p class="text-caption text-muted-foreground">{labels.current()}</p>
	<h2 class="mt-1 text-goal wrap-anywhere">{periodTitle(kind, period.from, today)}</h2>
	<Loadable resource={current}>
		{#snippet children({ review, focus }: Loaded<typeof current>)}
			{const state = $derived(reviewState(review))}
			<p class="mt-3"><span class="chip">{stateLabels[state]()}</span></p>
			{#if review.content.trim()}
				<p class="mt-3 line-clamp-3 max-w-prose wrap-anywhere">{plainText(review.content)}</p>
			{/if}
			{#if focus}
				<h3 class="mt-4 text-caption text-muted-foreground">{labels.focus()}</h3>
				<p class="mt-0.5 text-task wrap-anywhere">{focus}</p>
			{/if}
			<div class="mt-5 flex flex-wrap gap-2.5">
				<a
					class="button-solid max-md:flex-auto"
					href={resolve('/(app)/reviews/[kind]/[date]', { kind, date: period.from })}
				>
					{openLabels[state]()}
				</a>
				<a
					class="button max-md:flex-auto"
					href={resolve('/(app)/reviews/[kind]/[date]', {
						kind,
						date: stepPeriod(kind, today, -1).from
					})}
				>
					{labels.previous()}
				</a>
			</div>
		{/snippet}
	</Loadable>
</section>

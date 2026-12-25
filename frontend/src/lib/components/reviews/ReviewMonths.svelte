<script lang="ts">
	import { resolve } from '$app/paths';
	import type { ReviewMonthSummary } from '#lib/api/reviews.js';
	import { m } from '#lib/paraglide/messages.js';
	import { monthName } from '#lib/reviews/period.js';
	import { moodOf } from '#lib/reviews/summary.js';

	let { months }: { months: ReviewMonthSummary[] } = $props();

	const most = $derived(Math.max(1, ...months.map(({ tasksCompleted }) => tasksCompleted)));

	function describe({ mood, achievementCount, fulfilledWishCount }: ReviewMonthSummary): string {
		const word = moodOf(mood.average)?.label();
		return [
			word && m.review_month_mood({ mood: word }),
			achievementCount > 0 && m.review_month_achievements({ count: achievementCount }),
			fulfilledWishCount > 0 && m.review_month_wishes({ count: fulfilledWishCount })
		]
			.filter(Boolean)
			.join(', ');
	}
</script>

<section class="card">
	<h2 class="text-heading">{m.review_months()}</h2>
	<p class="mt-1 text-caption text-muted-foreground">{m.review_months_hint()}</p>
	<ul class="mt-2">
		{#each months as month (month.periodStart)}
			{const detail = $derived(describe(month))}
			<li class="border-b border-hairline last:border-b-0">
				<a
					class="group block min-h-11 py-2.5"
					href={resolve('/(app)/reviews/[kind]/[date]', {
						kind: 'monthly',
						date: month.periodStart
					})}
				>
					<span class="flex items-center gap-3">
						<span
							class="w-24 shrink-0 font-semibold underline-offset-4 pointer-fine:group-hover:underline"
						>
							{monthName(month.periodStart)}
						</span>
						<span aria-hidden="true" class="min-w-0 flex-1">
							<span
								class="block h-3 rounded-full bg-ink"
								style:width="{(month.tasksCompleted / most) * 100}%"
							></span>
						</span>
						<span class="sr-only">{m.review_month_tasks({ count: month.tasksCompleted })}</span>
						<span aria-hidden="true" class="shrink-0 text-caption font-bold tabular-nums">
							{month.tasksCompleted}
						</span>
					</span>
					{#if detail}
						<span class="block text-caption text-muted-foreground">{detail}</span>
					{/if}
				</a>
			</li>
		{/each}
	</ul>
</section>

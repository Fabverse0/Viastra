<script lang="ts">
	import { resolve } from '$app/paths';
	import type { Area } from '#lib/api/areas.js';
	import type { GoalDetail } from '#lib/api/goals.js';
	import { formatShortDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import GoalRing from './GoalRing.svelte';
	import GoalStatus from './GoalStatus.svelte';
	import AreaLabel from './ui/AreaLabel.svelte';

	let { goal, area, today }: { goal: GoalDetail; area?: Area; today: string } = $props();

	const open = $derived(
		goal.milestones.filter(({ archivedAt, completedAt }) => !archivedAt && !completedAt)
	);
</script>

<article class="card front">
	<div class="heading">
		<h2 class="text-goal wrap-anywhere">
			<a class="link" href={resolve('/(app)/goals/[id]', { id: goal.id })}>{goal.title}</a>
		</h2>
		<p class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-ink-soft">
			<span class="inline-flex min-w-0 text-ink"><AreaLabel {area} /></span>
			{m.goal_until({ date: formatShortDay(goal.endDate) })}
		</p>
	</div>
	<div class="circle"><GoalRing {goal} milestones={goal.milestones} /></div>
	<div class="state">
		<GoalStatus {goal} {today} />
	</div>
	{#if open.length > 0}
		<div class="steps">
			<p class="text-caption font-semibold text-signal">{m.milestone_now()}</p>
			<p class="text-task wrap-anywhere">{open[0].title}</p>
			{#if open.length > 1}
				<!-- A phone shows these on the page of the goal. -->
				<div class="max-lg:hidden">
					<p class="mt-5 mb-1 text-caption font-semibold text-ink-soft">{m.milestone_after()}</p>
					<ul class="space-y-2">
						{#each open.slice(1, 4) as { id, title, dueDate } (id)}
							<li class="flex items-baseline justify-between gap-4">
								<span class="line-clamp-2 min-w-0 wrap-anywhere">{title}</span>
								{#if dueDate}
									<span class="shrink-0 text-caption text-ink-soft">{formatShortDay(dueDate)}</span>
								{/if}
							</li>
						{/each}
					</ul>
				</div>
			{/if}
		</div>
	{/if}
</article>

<style>
	.front {
		position: relative;
	}
	/* The whole card opens the goal, while a screen reader only hears the title. */
	.link::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: var(--radius-card);
	}
	.link:focus-visible {
		outline: none;
	}
	.link:focus-visible::after {
		outline: 3px solid var(--color-focus-ring);
		outline-offset: 2px;
	}
	.circle {
		display: grid;
		justify-items: center;
		margin-block: 1.25rem;
	}
	.state,
	.steps {
		text-align: center;
	}
	.steps {
		margin-top: 1rem;
	}
	@media (width >= 48rem) {
		.front {
			display: grid;
			grid-template-columns: auto minmax(0, 1fr);
			column-gap: 2.25rem;
			align-content: center;
		}
		.circle {
			grid-row: 1 / 4;
			margin-block: 0.25rem;
		}
		.heading,
		.state,
		.steps {
			grid-column: 2;
			text-align: start;
		}
		.state {
			margin-top: 1.25rem;
		}
	}
	@media (width >= 64rem) {
		.front:has(.steps) {
			grid-template-columns: auto minmax(0, 1fr) minmax(0, 1fr);
			grid-template-rows: auto 1fr;
		}
		.steps {
			grid-row: 1 / 3;
			grid-column: 3;
			align-self: center;
			margin-top: 0;
		}
	}
	@media (hover: hover) and (pointer: fine) {
		.front:hover .link {
			text-decoration: underline;
			text-underline-offset: 4px;
		}
	}
</style>

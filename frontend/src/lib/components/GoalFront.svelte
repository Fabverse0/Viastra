<script lang="ts">
	import { resolve } from '$app/paths';
	import type { Area } from '#lib/api/areas.js';
	import type { GoalDetail } from '#lib/api/goals.js';
	import { formatShortDay } from '#lib/dates.js';
	import { describeProgress } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import GoalRing from './GoalRing.svelte';
	import GoalStatus from './GoalStatus.svelte';
	import AreaLabel from './ui/AreaLabel.svelte';

	let { goal, area, today }: { goal: GoalDetail; area?: Area; today: string } = $props();

	const next = $derived(
		goal.milestones.find(({ archivedAt, completedAt }) => !archivedAt && !completedAt)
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
	<div class="ring"><GoalRing {goal} milestones={goal.milestones} /></div>
	<div class="state">
		<GoalStatus {goal} {today} />
		{#if goal.progressType === 'target'}
			<p class="mt-1 wrap-anywhere text-ink-soft">{describeProgress(goal)}</p>
		{/if}
		{#if next}
			<p class="mt-4 text-caption font-semibold text-signal">{m.milestone_now()}</p>
			<p class="text-task wrap-anywhere">{next.title}</p>
		{/if}
	</div>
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
	.ring {
		display: grid;
		justify-items: center;
		margin-block: 1.25rem;
	}
	.state {
		text-align: center;
	}
	@media (width >= 48rem) {
		.front {
			display: grid;
			grid-template-columns: auto minmax(0, 1fr);
			column-gap: 2.25rem;
			row-gap: 1.25rem;
			align-content: start;
		}
		.ring {
			grid-row: 1 / 3;
			margin-block: 0.25rem;
		}
		.heading,
		.state {
			grid-column: 2;
			text-align: start;
		}
	}
	@media (hover: hover) and (pointer: fine) {
		.front:hover .link {
			text-decoration: underline;
			text-underline-offset: 4px;
		}
	}
</style>

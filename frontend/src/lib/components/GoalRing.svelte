<script lang="ts">
	import type { Goal, Milestone } from '#lib/api/goals.js';
	import { describeProgress } from '#lib/goals/describe.js';
	import { ringSegments } from '#lib/goals/status.js';
	import { m } from '#lib/paraglide/messages.js';
	import Ring from './ui/Ring.svelte';

	let { goal, milestones }: { goal: Goal; milestones: Milestone[] } = $props();

	// Only here do the milestones say something about the progress.
	const segments = $derived(goal.progressType === 'auto' ? ringSegments(milestones) : []);
</script>

{#snippet middle(value: string, detail?: string)}
	<b class="text-[3.25rem] leading-none font-[750] tracking-[-0.045em]">{value}</b>
	{#if detail}<span class="mt-1 text-ink-soft">{detail}</span>{/if}
{/snippet}

<Ring progress={goal.progress} {segments} label={describeProgress(goal)}>
	{#if segments.length > 0}
		{@render middle(
			String(segments.filter(({ done }) => done).length),
			m.goal_of_milestones({ total: segments.length })
		)}
	{:else if goal.progress === null}
		<span class="text-ink-soft">{m.goal_no_milestones()}</span>
	{:else}
		{@render middle(`${goal.progress}%`)}
	{/if}
</Ring>

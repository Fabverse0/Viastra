<script lang="ts">
	import type { Goal } from '#lib/api/goals.js';
	import { describeProgress } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';

	let { goal }: { goal: Goal } = $props();
</script>

<!-- The text says the same as the bar, and more. -->
{#if goal.progress !== null}
	<progress
		class="mt-2 block h-2 w-full"
		value={goal.progress}
		max="100"
		aria-label={m.goal_progress()}
	></progress>
{/if}
<p class="mt-1 text-sm text-muted-foreground">{describeProgress(goal)}</p>

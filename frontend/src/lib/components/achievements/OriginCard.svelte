<script lang="ts">
	import { resolve } from '$app/paths';
	import { getGoal } from '#lib/api/goals.js';
	import { useResource } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';

	let { goalId, milestoneId }: { goalId: string; milestoneId: string | null } = $props();

	// Only for the names. The link works without them, so a failure is not worth a message.
	const goal = useResource((signal) => getGoal(goalId, { signal }));
	const milestone = $derived(goal.data?.milestones.find(({ id }) => id === milestoneId));
</script>

<section class="card">
	<h2 class="mb-1 text-heading">{m.achievement_origin()}</h2>
	<a
		class="flex min-h-12 flex-wrap items-baseline gap-x-2 py-3 wrap-anywhere"
		href={resolve('/(app)/goals/[id]', { id: goalId })}
	>
		<span class="text-sm text-ink-soft">{m.note_goal()}</span>
		<span class="font-semibold underline underline-offset-4">
			{goal.data?.title ?? m.achievement_origin_open()}
		</span>
	</a>
	{#if milestone}
		<p class="mb-3 flex flex-wrap items-baseline gap-x-2 wrap-anywhere">
			<span class="text-sm text-ink-soft">{m.note_milestone()}</span>
			<span class="font-semibold">{milestone.title}</span>
		</p>
	{/if}
	<p class="text-caption text-ink-soft">
		{milestoneId ? m.achievement_follows_milestone() : m.achievement_follows_goal()}
	</p>
</section>

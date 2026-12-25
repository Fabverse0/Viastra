<script lang="ts">
	import { resolve } from '$app/paths';
	import type { Area } from '#lib/api/areas.js';
	import type { GoalStatus } from '#lib/api/goals.js';
	import ShowMore from '#lib/components/ShowMore.svelte';
	import AreaLabel from '#lib/components/ui/AreaLabel.svelte';
	import Ring from '#lib/components/ui/Ring.svelte';
	import { statusLabels } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';

	type Row = { id: string; title: string; status: GoalStatus; progress: number | null };
	let {
		groups,
		areas
	}: {
		groups: { id: string; name: string; goals: Row[] }[];
		/** Knows the icons. The names come with the groups. */
		areas: Area[];
	} = $props();

	const lookOf = (id: string, name: string) => {
		const area = areas.find((one) => one.id === id);
		return { name, icon: area?.icon ?? 'circle', color: area?.color ?? 'gray' };
	};
</script>

{#each groups as { id, name, goals } (id)}
	<h3 class="mt-4 text-base"><AreaLabel area={lookOf(id, name)} /></h3>
	<ShowMore items={goals} limit={4}>
		{#snippet children(shown: Row[])}
			<ul>
				{#each shown as goal (goal.id)}
					<li>
						<a
							class="group flex min-h-12 items-center gap-3 py-1.5"
							href={resolve('/(app)/goals/[id]', { id: goal.id })}
						>
							<Ring progress={goal.progress} label="" compact />
							<span class="min-w-0 flex-1">
								<span
									class="block text-task wrap-anywhere underline-offset-4 pointer-fine:group-hover:underline"
								>
									{goal.title}
								</span>
								<span class="block text-caption text-muted-foreground">
									{goal.progress === null
										? m.goal_no_progress()
										: m.goal_percent({ percent: goal.progress })}
								</span>
								{#if goal.status !== 'active'}
									<span class="chip mt-1">{statusLabels[goal.status]()}</span>
								{/if}
							</span>
						</a>
					</li>
				{/each}
			</ul>
		{/snippet}
	</ShowMore>
{/each}

<script lang="ts">
	import { resolve } from '$app/paths';
	import { getFocusDays } from '#lib/api/tasks.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import Stamp from '#lib/components/ui/Stamp.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { monthOf, rangeSearch, stampDays } from '#lib/timeline/period.js';

	let { month, today, selected }: { month: string; today: string; selected: string } = $props();
	const resource = useResource(async (signal) =>
		stampDays((await getFocusDays(monthOf(month), { signal })).days)
	);
</script>

<Loadable {resource}>
	{#snippet children(days: Loaded<typeof resource>)}
		<p class="text-sm text-ink-soft">
			{days.length === 0
				? m.timeline_caps_none()
				: days.length === 1
					? m.timeline_caps_one()
					: m.timeline_caps_count({ count: days.length })}
		</p>
		{#if days.length}
			<ul class="-mx-1 mt-3 flex flex-wrap gap-2">
				{#each days as day (day)}
					<li>
						<!-- eslint-disable svelte/no-navigation-without-resolve -->
						<a
							class={[
								'block size-13.5 rounded-full p-1',
								{ 'text-signal': day === today, 'bg-wash': day === selected }
							]}
							href={resolve('/(app)/timeline') +
								rangeSearch({ from: day, to: day }) +
								'#timeline-days'}
							aria-current={day === selected ? 'date' : undefined}
						>
							<Stamp date={day} small />
						</a>
						<!-- eslint-enable svelte/no-navigation-without-resolve -->
					</li>
				{/each}
			</ul>
		{/if}
	{/snippet}
</Loadable>

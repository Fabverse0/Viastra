<script lang="ts">
	import { resolve } from '$app/paths';
	import type { Achievement } from '#lib/api/achievements.js';
	import type { Area } from '#lib/api/areas.js';
	import { sourceLabel } from '#lib/achievements/labels.js';
	import AreaLabel from '#lib/components/ui/AreaLabel.svelte';
	import { formatDayOfYear, formatShortDay } from '#lib/dates.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import UsedSwitch from './UsedSwitch.svelte';

	let {
		achievement,
		area,
		accept
	}: {
		achievement: Achievement;
		area?: Area;
		/** Shows the answer of the server. */
		accept: (answer: Achievement) => void;
	} = $props();
</script>

<li
	class="flex flex-wrap items-center gap-x-6 border-t border-hairline py-3 first:border-t-0 first:pt-0 last:pb-0"
>
	<div class="min-w-0 flex-[1_1_18rem]">
		<h3 class="text-task">
			<a
				id={'entry-' + achievement.id}
				class="flex min-h-11 items-center py-1.5 wrap-anywhere underline-offset-4 pointer-fine:hover:underline"
				href={resolve('/(app)/achievements/[id]', { id: achievement.id })}
			>
				<span class="min-w-0">{achievement.title}</span>
			</a>
		</h3>
		<p class="flex flex-wrap items-center gap-x-4 gap-y-1 text-caption text-ink-soft">
			<time class="tabular-nums" datetime={achievement.date}>
				{formatDayOfYear(achievement.date)}
			</time>
			{#if area}
				<span class="min-w-0 text-ink">
					<AreaLabel area={{ ...area, name: areaLabel(area) }} />
				</span>
			{/if}
			<span>{sourceLabel(achievement)}</span>
			{#if achievement.linkedinPostedOn}
				<span>
					{m.achievement_posted_short({ date: formatShortDay(achievement.linkedinPostedOn) })}
				</span>
			{/if}
		</p>
	</div>
	{#if achievement.archivedAt === null}
		<div class="flex flex-wrap gap-x-6">
			<UsedSwitch {achievement} field="inCv" {accept} />
			<UsedSwitch {achievement} field="inPortfolio" {accept} />
		</div>
	{/if}
</li>

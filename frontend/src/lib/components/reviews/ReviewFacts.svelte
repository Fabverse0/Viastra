<script lang="ts">
	import type { ReviewSummary } from '#lib/api/reviews.js';
	import { moods } from '#lib/moods.js';
	import { m } from '#lib/paraglide/messages.js';
	import { isQuiet, moodOf } from '#lib/reviews/summary.js';

	let {
		summary,
		running
	}: {
		summary: ReviewSummary;
		/** Whether the period is not over yet. */
		running: boolean;
	} = $props();

	const { activity, consistency, mood } = $derived(summary);
	const word = $derived(moodOf(mood.average));
</script>

<section class="card bg-paper-strong!">
	<h2 class="text-heading">{m.review_summary()}</h2>
	{#if isQuiet(summary)}
		<p class="mt-2 max-w-prose text-muted-foreground">{m.review_quiet()}</p>
	{:else}
		{#if running}<p class="mt-1 text-caption text-muted-foreground">{m.review_so_far()}</p>{/if}
		<dl class="mt-4 grid grid-cols-2 gap-x-4 gap-y-5">
			<div class="min-w-0">
				<dt class="text-caption text-muted-foreground">{m.review_tasks()}</dt>
				<dd class="value">{activity.tasksCompleted}</dd>
				{#if activity.notesCreated > 0}
					<dd class="text-caption text-muted-foreground">
						{m.review_notes()}: {activity.notesCreated}
					</dd>
				{/if}
			</div>
			<div class="min-w-0">
				<dt class="text-caption text-muted-foreground">{m.review_mood()}</dt>
				{#if word}
					<dd class="value flex items-end gap-2">
						<span aria-hidden="true" class="bars">
							{#each moods as { value } (value)}
								<i class={{ chosen: value === word.value }} style:height="{0.25 + value * 0.25}rem"
								></i>
							{/each}
						</span>
						{word.label()}
					</dd>
					<dd class="text-caption text-muted-foreground">
						{m.review_mood_days({ count: mood.daysRecorded })}
					</dd>
				{:else}
					<dd class="mt-1">{m.review_mood_none()}</dd>
				{/if}
			</div>
			<div class="col-span-2 min-w-0">
				<dt class="text-caption text-muted-foreground">{m.review_consistency()}</dt>
				{#if consistency.percent === null}
					<dd class="mt-1">{m.review_consistency_none()}</dd>
				{:else}
					<dd class="value">
						{m.review_consistency_value({
							done: consistency.done,
							scheduled: consistency.scheduled
						})}
					</dd>
					<dd class="max-w-prose text-caption text-muted-foreground">
						{m.review_consistency_hint()}
					</dd>
				{/if}
			</div>
		</dl>
	{/if}
</section>

<style>
	.value {
		min-height: 2.125rem;
		font-size: var(--text-goal);
		font-weight: 720;
		letter-spacing: -0.02em;
		line-height: 2.125rem;
		font-variant-numeric: tabular-nums;
	}
	.bars {
		display: flex;
		align-items: flex-end;
		gap: 0.1875rem;
		padding-bottom: 0.375rem;
	}
	i {
		width: 0.375rem;
		border-radius: 0.1875rem;
		background: color-mix(in srgb, var(--color-ink) 18%, transparent);
	}
	.chosen {
		background: var(--color-ink);
	}
</style>

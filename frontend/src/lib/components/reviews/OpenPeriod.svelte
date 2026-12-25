<script lang="ts">
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import type { ReviewKind } from '#lib/api/reviews.js';
	import { isDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { FIRST_DAY, monthName, periodAt, periodTitle, stepPeriod } from '#lib/reviews/period.js';

	let { kind, today }: { kind: ReviewKind; today: string } = $props();

	// The one before is the most likely wish.
	const start = untrack(() => stepPeriod(kind, today, -1).from);
	let day = $state(start);
	let year = $state(start.slice(0, 4));
	let month = $state(start.slice(5, 7));

	const thisYear = $derived(Number(today.slice(0, 4)));
	const years = $derived(Array.from({ length: 10 }, (_, index) => String(thisYear - index)));
	const months = Array.from({ length: 12 }, (_, index) => String(index + 1).padStart(2, '0'));
	const date = $derived(
		{ weekly: day, monthly: `${year}-${month}-01`, yearly: `${year}-01-01` }[kind]
	);
	const valid = $derived(isDay(date) && date >= FIRST_DAY && periodAt(kind, date).from <= today);

	function open(event: SubmitEvent) {
		event.preventDefault();
		if (!valid) return;
		void goto(resolve('/(app)/reviews/[kind]/[date]', { kind, date: periodAt(kind, date).from }));
	}
</script>

<form onsubmit={open} novalidate>
	{#if kind === 'weekly'}
		<label class="block text-sm font-semibold">
			{m.review_open_week()}
			<input type="date" class="field mt-1" max={today} bind:value={day} data-autofocus />
		</label>
	{:else}
		<div class="grid gap-3 min-[26rem]:grid-cols-2">
			{#if kind === 'monthly'}
				<label class="block text-sm font-semibold">
					{m.review_open_month()}
					<select class="field mt-1" bind:value={month} data-autofocus>
						{#each months as value (value)}
							<option {value}>{monthName(`2027-${value}-01`)}</option>
						{/each}
					</select>
				</label>
			{/if}
			<label class="block text-sm font-semibold">
				{m.review_open_year()}
				<select
					class="field mt-1"
					bind:value={year}
					data-autofocus={kind === 'yearly' || undefined}
				>
					{#each years as value (value)}<option {value}>{value}</option>{/each}
				</select>
			</label>
		</div>
	{/if}
	<p role="status" class="mt-3 text-caption text-muted-foreground">
		{valid ? '' : m.review_open_choose()}
	</p>
	<button class="button-solid mt-3 w-full" aria-disabled={!valid}>
		{valid
			? m.review_open_named({ period: periodTitle(kind, date, today) })
			: m.review_open_other()}
	</button>
</form>

<script lang="ts">
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import CapCard from '#lib/components/timeline/CapCard.svelte';
	import SectionTabs from '#lib/components/shell/SectionTabs.svelte';
	import TimelineList from '#lib/components/timeline/TimelineList.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { watchDay } from '#lib/data/watch-day.js';
	import { currentDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import {
		monthOf,
		periodOf,
		rangeSearch,
		readRange,
		weekOf,
		type Period,
		type Range
	} from '#lib/timeline/period.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const range = $derived(readRange(page.url.searchParams));
	let dayChange = $state(0);
	const today = $derived.by(() => {
		void dayChange;
		return currentDay(data.user.timeZone);
	});
	$effect(() =>
		watchDay(
			data.user.timeZone,
			() => today,
			() => dayChange++
		)
	);
	// Dates that are being typed may match a week, and the fields must not vanish then.
	let picking = $state(untrack(() => periodOf(range, today) === 'custom'));
	const period = $derived<Period>(picking ? 'custom' : periodOf(range, today));

	function show(next: Range) {
		// The path is resolved; the rule does not look inside a template.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		void goto(`${resolve('/(app)/timeline')}${rangeSearch(next)}`, { replace: true, reset: false });
	}

	function choose(next: Period) {
		const today = currentDay(data.user.timeZone);
		picking = next === 'custom';
		if (next === 'week') show(weekOf(today));
		else if (next === 'month') show(monthOf(today.slice(0, 7)));
		else if (next === 'all') show({ from: '', to: '' });
	}
</script>

<div class="periods">
	<PageHeader title={m.nav_timeline()}>
		{#snippet tabs()}
			<div class="flex flex-col items-start gap-3">
				<SectionTabs section="timeline" value="activity" />
				<Tabs
					items={[
						{ value: 'week', label: m.timeline_week() },
						{ value: 'month', label: m.timeline_month() },
						{ value: 'all', label: m.timeline_all() },
						{ value: 'custom', label: m.timeline_custom() }
					]}
					value={period}
					label={m.timeline_period()}
					size="small"
					onchange={choose}
				/>
			</div>
		{/snippet}
	</PageHeader>
</div>
{#if period === 'custom'}
	<div class="card mb-3.5 flex flex-wrap items-end gap-3">
		<label class="min-w-0 flex-[1_1_9rem] text-sm font-semibold md:max-w-60">
			{m.timeline_from()}
			<input
				type="date"
				class="field mt-1"
				value={range.from}
				onchange={(event) => show({ ...range, from: event.currentTarget.value })}
			/>
		</label>
		<label class="min-w-0 flex-[1_1_9rem] text-sm font-semibold md:max-w-60">
			{m.timeline_to()}
			<input
				type="date"
				class="field mt-1"
				value={range.to}
				onchange={(event) => show({ ...range, to: event.currentTarget.value })}
			/>
		</label>
	</div>
{/if}
<div class="grid grid-cols-[minmax(0,1fr)] items-start gap-3.5 lg:grid-cols-12">
	<div class="min-w-0 lg:col-span-4">
		<CapCard {today} selected={range.from === range.to ? range.from : ''} />
	</div>
	<div id="timeline-days" class="min-w-0 lg:col-span-8" tabindex="-1">
		{#if range.from && range.to && range.to < range.from}
			<p role="alert">{m.error_date_range()}</p>
		{:else}
			{#key range.from + '/' + range.to}
				<TimelineList
					from={range.from}
					to={range.to}
					timeZone={data.user.timeZone}
					reset={() => {
						choose('all');
						document.getElementById('timeline-days')?.focus();
					}}
				/>
			{/key}
		{/if}
	</div>
</div>

<style>
	/* Four periods do not fit side by side on a phone, and a scrolling strip hides the last. */
	@media (width < 26rem) {
		.periods :global(.tabs.small) {
			display: grid;
			grid-template-columns: 1fr 1fr;
			width: 100%;
		}
	}
</style>

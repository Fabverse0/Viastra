<script lang="ts">
	import PageTitle from '#lib/components/PageTitle.svelte';
	import TimelineList from '#lib/components/timeline/TimelineList.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
	let from = $state('');
	let to = $state('');
	function reset() {
		from = '';
		to = '';
		document.getElementById('timeline-from')?.focus();
	}
</script>

<div class="mx-auto max-w-5xl">
	<PageTitle title={m.nav_timeline()} />
	<div class="mt-5 grid items-start gap-3.5 md:grid-cols-[minmax(14rem,1fr)_minmax(0,2fr)]">
		<div class="flex min-w-0 flex-wrap items-end gap-3 md:flex-col md:items-stretch">
			<label class="min-w-0 flex-[1_1_11rem] md:flex-none">
				{m.timeline_from()}
				<input id="timeline-from" type="date" class="field mt-1" bind:value={from} />
			</label>
			<label class="min-w-0 flex-[1_1_11rem] md:flex-none">
				{m.timeline_to()}
				<input type="date" class="field mt-1" bind:value={to} />
			</label>
			{#if from || to}<button class="button" onclick={reset}>{m.timeline_reset()}</button>{/if}
		</div>
		{#if from && to && to < from}
			<p role="alert">{m.error_date_range()}</p>
		{:else}
			{#key from + '/' + to}
				<TimelineList {from} {to} {reset} timeZone={data.user.timeZone} />
			{/key}
		{/if}
	</div>
</div>

<script lang="ts">
	import { resolve } from '$app/paths';
	import DayLog from '#lib/components/DayLog.svelte';
	import PageTitle from '#lib/components/PageTitle.svelte';
	import { formatDay, isDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { params }: PageProps = $props();
</script>

<div class="max-w-2xl">
	{#if isDay(params.date)}
		<PageTitle title={m.log_heading({ date: formatDay(params.date) })} />
		{#key params.date}
			<DayLog date={params.date} />
		{/key}
	{:else}
		<PageTitle title={m.not_found_heading()} />
		<p class="mt-2 mb-4 text-muted-foreground">{m.log_invalid_date()}</p>
		<a class="button" href={resolve('/(app)/log')}>{m.log_today()}</a>
	{/if}
</div>

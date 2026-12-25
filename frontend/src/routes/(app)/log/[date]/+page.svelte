<script lang="ts">
	import { resolve } from '$app/paths';
	import DayLog from '#lib/components/DayLog.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import { isDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { params, data }: PageProps = $props();
</script>

{#if isDay(params.date)}
	{#key params.date}
		<DayLog date={params.date} timeZone={data.user.timeZone} userId={data.user.id} />
	{/key}
{:else}
	<PageHeader title={m.not_found_heading()} />
	<EmptyState text={m.log_invalid_date()}>
		<a class="button" href={resolve('/(app)/log')}>{m.log_today()}</a>
	</EmptyState>
{/if}

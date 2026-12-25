<script lang="ts">
	import { resolve } from '$app/paths';
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import ActivityDetail from '#lib/components/timeline/ActivityDetail.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';
	let { params }: PageProps = $props();
</script>

<a class="button-quiet mb-1 -ml-3" href={resolve('/(app)/timeline')}>
	<CaretLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
	{m.timeline_back()}
</a>
{#key params.type + '/' + params.id}
	<ActivityDetail type={params.type} id={params.id} />
{/key}

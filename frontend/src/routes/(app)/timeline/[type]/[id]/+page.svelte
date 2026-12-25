<script lang="ts">
	import { resolve } from '$app/paths';
	import ActivityDetail from '#lib/components/timeline/ActivityDetail.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';
	let { params }: PageProps = $props();
</script>

<div class="mx-auto max-w-3xl">
	<a
		class="inline-flex min-h-12 items-center underline underline-offset-4"
		href={resolve('/(app)/timeline')}
	>
		{m.timeline_back()}
	</a>
	{#key params.type + '/' + params.id}
		<ActivityDetail type={params.type} id={params.id} />
	{/key}
</div>

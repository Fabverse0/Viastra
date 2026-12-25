<script lang="ts">
	import { resolve } from '$app/paths';
	import GoalView from '#lib/components/GoalView.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { params }: PageProps = $props();
</script>

<div class="max-w-2xl">
	<a
		class="inline-flex min-h-11 items-center underline underline-offset-4"
		href={resolve('/(app)/goals')}
	>
		{m.goal_back()}
	</a>
	<!-- Starts over for another goal, so that the old one never stays on screen when loading fails. -->
	{#key params.id}
		<GoalView id={params.id} />
	{/key}
</div>

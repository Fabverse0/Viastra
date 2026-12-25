<script lang="ts">
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import { resolve } from '$app/paths';
	import GoalView from '#lib/components/GoalView.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { params }: PageProps = $props();
</script>

<a class="button-quiet mb-1 -ml-3" href={resolve('/(app)/goals')}>
	<CaretLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
	{m.goal_back()}
</a>
<!-- Starts over for another goal, so that the old one never stays on screen when loading fails. -->
{#key params.id}
	<GoalView id={params.id} />
{/key}

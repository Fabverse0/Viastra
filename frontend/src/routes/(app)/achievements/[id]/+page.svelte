<script lang="ts">
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import { resolve } from '$app/paths';
	import AchievementView from '#lib/components/achievements/AchievementView.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { data, params }: PageProps = $props();
</script>

<a class="button-quiet mb-1 -ml-3" href={resolve('/(app)/achievements')}>
	<CaretLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
	{m.achievement_back()}
</a>
<!-- Starts over for another achievement, so that the old one never stays when loading fails. -->
{#key params.id}
	<AchievementView id={params.id} user={data.user} />
{/key}

<script lang="ts">
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import { resolve } from '$app/paths';
	import VisionDetail from '#lib/components/vision/VisionDetail.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { params }: PageProps = $props();
</script>

<!-- eslint-disable svelte/no-navigation-without-resolve -- Only the query is added. -->
<a class="button-quiet mb-1 -ml-3" href="{resolve('/(app)/vision')}?view=board">
	<CaretLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
	{m.vision_back()}
</a>
<!-- eslint-enable svelte/no-navigation-without-resolve -->
<!-- Starts over for another item, so that the old one never stays on screen when loading fails. -->
{#key params.id}
	<VisionDetail id={params.id} />
{/key}

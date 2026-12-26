<script lang="ts">
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import { resolve } from '$app/paths';
	import WishDetail from '#lib/components/vision/WishDetail.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { params, data }: PageProps = $props();
</script>

<a class="button-quiet mb-1 -ml-3" href={resolve('/(app)/vision')}>
	<CaretLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
	{m.wish_back()}
</a>
<!-- Starts over for another wish, so that the old one never stays on screen when loading fails. -->
{#key params.id}
	<WishDetail id={params.id} timeZone={data.user.timeZone} />
{/key}

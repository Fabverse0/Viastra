<script lang="ts">
	import { refusal } from '#lib/calendar/errors.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';

	let { error }: { error: unknown } = $props();
	const text = $derived(refusal(error));
</script>

<div role="alert">
	{#if text}<p class="my-2 text-late">{text}</p>{/if}
</div>
{#if !text}<ErrorNote {error} />{/if}

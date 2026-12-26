<script lang="ts">
	import { visionErrorText } from '#lib/vision/errors.js';

	let {
		error,
		about
	}: {
		error: unknown;
		/** Names the item, where the message does not stand beside it. */
		about?: string;
	} = $props();
</script>

<!-- Always there, because a screen reader only announces changes inside an existing alert. -->
<div role="alert">
	{#if error !== undefined}<p class="my-2 text-destructive">
			{#if about}<b>{about}:</b>{/if}
			{visionErrorText(error)}
		</p>{/if}
</div>

<script lang="ts">
	import { errorText } from '#lib/errors.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		error,
		stale = false,
		onretry
	}: {
		/** Nothing is shown while it is undefined. */
		error: unknown;
		/** Whether older data is still on screen. */
		stale?: boolean;
		onretry?: () => void;
	} = $props();
</script>

<!-- Always there, because a screen reader only announces changes inside an existing alert. -->
<div role="alert">
	{#if error !== undefined}
		<p class="my-2 text-destructive">{stale ? m.stale_data() : errorText(error)}</p>
		{#if onretry}
			<button type="button" class="button mb-4" onclick={onretry}>{m.try_again()}</button>
		{/if}
	{/if}
</div>

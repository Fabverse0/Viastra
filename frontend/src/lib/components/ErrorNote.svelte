<script lang="ts">
	import { rememberFocus } from '#lib/data/focus.js';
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
		/** Returns a promise for as long as it is trying. */
		onretry?: () => unknown;
	} = $props();

	let retrying = $state(false);

	async function retry() {
		if (retrying) return;
		// This button disappears when it works.
		const restoreFocus = rememberFocus();
		retrying = true;
		try {
			await onretry?.();
		} finally {
			retrying = false;
		}
		await restoreFocus();
	}
</script>

<!-- Always there, because a screen reader only announces changes inside an existing alert. -->
<div role="alert">
	{#if error !== undefined}
		<p class="my-2 text-destructive">{stale ? m.stale_data() : errorText(error)}</p>
		{#if onretry}
			<button type="button" class="button mb-4" aria-disabled={retrying} onclick={retry}>
				{m.try_again()}
			</button>
		{/if}
	{/if}
</div>

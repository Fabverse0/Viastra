<script lang="ts">
	import { visionErrorText } from '#lib/vision/errors.js';

	let { error }: { error: unknown } = $props();
</script>

<!-- Always there, because a screen reader only announces changes inside an existing alert. -->
<div role="alert">
	{#if error !== undefined}<p class="my-2 text-destructive">{visionErrorText(error)}</p>{/if}
</div>

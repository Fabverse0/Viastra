<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		text,
		children
	}: {
		/** One sentence. */
		text: string;
		/** One button or link. */
		children?: Snippet;
	} = $props();
</script>

<div class="flex flex-col items-start gap-3 py-3">
	<p class="max-w-prose text-muted-foreground">{text}</p>
	{@render children?.()}
</div>

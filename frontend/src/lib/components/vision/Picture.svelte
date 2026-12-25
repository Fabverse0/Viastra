<script lang="ts">
	import ImageBrokenIcon from 'phosphor-svelte/lib/ImageBrokenIcon';
	import { m } from '#lib/paraglide/messages.js';

	let {
		src,
		whole = false
	}: {
		/** On another server, which only learns that someone loads it. */
		src: string;
		/** Shows all of the picture instead of filling the space with it. */
		whole?: boolean;
	} = $props();

	let failed = $state<string>();
</script>

<!-- The title always stands beside it, so the picture itself has nothing to add for a screen reader. -->
<span class="block size-full overflow-hidden bg-wash">
	{#if failed === src}
		<span
			class="grid size-full place-content-center justify-items-center gap-2 p-3 text-center text-caption text-ink-soft"
		>
			<ImageBrokenIcon weight="bold" size="1.5rem" aria-hidden="true" />
			{m.vision_picture_failed()}
		</span>
	{:else}
		<img
			class={['size-full', whole ? 'object-contain' : 'object-cover']}
			loading="lazy"
			decoding="async"
			referrerpolicy="no-referrer"
			width="800"
			height="600"
			alt=""
			{src}
			onerror={() => (failed = src)}
		/>
	{/if}
</span>

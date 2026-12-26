<script lang="ts">
	import { online } from 'svelte/reactivity/window';
	import CloudSlashIcon from 'phosphor-svelte/lib/CloudSlashIcon';
	import { m } from '#lib/paraglide/messages.js';
</script>

<!-- Always there, because a screen reader only announces changes inside an existing region. -->
<div role="status">
	{#if online.current === false}
		<p class="on-panel mb-4 flex items-center gap-3 rounded-block bg-panel px-4 py-3 text-on-ink">
			<CloudSlashIcon weight="bold" size="1.375rem" class="shrink-0" aria-hidden="true" />
			{m.shell_offline()}
		</p>
	{/if}
</div>

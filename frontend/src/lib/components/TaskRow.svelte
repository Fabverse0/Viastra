<script lang="ts">
	import type { ComponentProps } from 'svelte';
	import TaskLine from './TaskLine.svelte';

	let props: ComponentProps<typeof TaskLine> = $props();
</script>

<li class="border-b border-hairline last:border-b-0"><TaskLine {...props} /></li>

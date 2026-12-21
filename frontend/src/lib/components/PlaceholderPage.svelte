<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';

	let { title, detail }: { title: string; detail: string } = $props();
</script>

<svelte:head>
	<title>{title} | {m.app_name()}</title>
</svelte:head>

<h1 class="text-2xl font-semibold">{title}</h1>
<p class="mt-2 text-muted-foreground">{detail}</p>

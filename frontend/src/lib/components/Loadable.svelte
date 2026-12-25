<script lang="ts" generics="T">
	import type { Snippet } from 'svelte';
	import type { Resource } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import ErrorNote from './ErrorNote.svelte';

	let { resource, children }: { resource: Resource<T>; children: Snippet<[T]> } = $props();
</script>

<ErrorNote
	error={resource.error}
	stale={resource.data !== undefined}
	onretry={() => void resource.reload()}
/>
{#if resource.data !== undefined}
	{@render children(resource.data)}
{:else if resource.error === undefined}
	<p role="status" class="mt-4 text-muted-foreground">{m.loading()}</p>
{/if}

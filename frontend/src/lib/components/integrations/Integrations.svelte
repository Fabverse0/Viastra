<script lang="ts">
	import { listIntegrations } from '#lib/api/integrations.js';
	import { useResource } from '#lib/data/resource.svelte.js';
	import RepoList from './RepoList.svelte';
	import ServiceCard from './ServiceCard.svelte';

	const services = useResource((signal) => listIntegrations({ signal }));
</script>

<ServiceCard provider="github" {services}>
	{#snippet children(connected: boolean)}
		<RepoList {connected} />
	{/snippet}
</ServiceCard>
<ServiceCard provider="wakatime" {services} />

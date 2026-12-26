<script lang="ts">
	import {
		connectGitHub,
		connectWakaTime,
		listIntegrations,
		type Integration
	} from '#lib/api/integrations.js';
	import { useResource } from '#lib/data/resource.svelte.js';
	import ObsidianCard from './ObsidianCard.svelte';
	import RepoList from './RepoList.svelte';
	import ServiceCard from './ServiceCard.svelte';

	const services = useResource((signal) => listIntegrations({ signal }));
</script>

<ServiceCard provider="github" {services} send={connectGitHub}>
	{#snippet children(item: Integration | undefined)}
		<RepoList connected={item !== undefined} />
	{/snippet}
</ServiceCard>
<ServiceCard provider="wakatime" {services} send={connectWakaTime} />
<ObsidianCard {services} />

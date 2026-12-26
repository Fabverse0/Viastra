<script lang="ts">
	import { listGitHubRepos, type GitHubRepo } from '#lib/api/integrations.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import ShowMore from '#lib/components/ShowMore.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { findRepos } from '#lib/integrations/status.js';
	import { m } from '#lib/paraglide/messages.js';
	import RepoRow from './RepoRow.svelte';

	/** Whether there is a connection. Repositories stay listed after it ends. */
	let { connected }: { connected: boolean } = $props();

	const list = useResource((signal) => listGitHubRepos({ signal }));
	const few = 8;
	let query = $state('');

	function saved(changed: GitHubRepo) {
		if (!list.data) return;
		list.data = {
			repos: list.data.repos.map((repo) => (repo.id === changed.id ? changed : repo))
		};
	}
</script>

{#if connected || list.data?.repos.length}
	<h3 class="mt-4 font-bold">{m.integration_repos()}</h3>
	<Loadable resource={list}>
		{#snippet children({ repos }: Loaded<typeof list>)}
			{#if repos.length === 0}
				<p class="text-ink-soft">{m.integration_repos_empty()}</p>
			{:else}
				{#if repos.length > few}
					<input
						class="field my-2"
						type="search"
						aria-label={m.integration_repos_search()}
						placeholder={m.integration_repos_search()}
						bind:value={query}
					/>
				{/if}
				{const found = $derived(findRepos(repos, query))}
				<p role="status" class="text-ink-soft">
					{found.length === 0 ? m.integration_repos_none() : ''}
				</p>
				<ShowMore items={found} limit={few}>
					{#snippet children(shown: GitHubRepo[])}
						<ul>
							{#each shown as repo (repo.id)}
								<li class="border-t border-hairline py-3 first:border-t-0">
									<RepoRow {repo} onsaved={saved} />
								</li>
							{/each}
						</ul>
					{/snippet}
				</ShowMore>
			{/if}
		{/snippet}
	</Loadable>
{/if}

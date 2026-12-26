<script lang="ts">
	import { patchGitHubRepo, type GitHubRepo, type GitHubRepoPatch } from '#lib/api/integrations.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { errorText } from '#lib/errors.js';
	import { whyOff } from '#lib/integrations/status.js';
	import { m } from '#lib/paraglide/messages.js';

	let { repo, onsaved }: { repo: GitHubRepo; onsaved: (changed: GitHubRepo) => void } = $props();

	const id = $props.id();
	const action = new Action();
	const off = $derived(whyOff(repo));

	function toggle(event: MouseEvent, patch: GitHubRepoPatch) {
		// The box follows what is saved, not the click.
		event.preventDefault();
		if (!action.pending) void action.run(() => patchGitHubRepo(repo.id, patch), onsaved);
	}
</script>

<!-- eslint-disable svelte/no-navigation-without-resolve -->
<a id="{id}-name" class="name" href={repo.url} target="_blank" rel="noopener noreferrer">
	{repo.name}
	<span class="sr-only">{m.integration_new_tab()}</span>
</a>
<!-- eslint-enable svelte/no-navigation-without-resolve -->
{#if repo.description}
	<p class="line-clamp-2 text-caption text-ink-soft">{repo.description}</p>
{/if}
<p class="flex flex-wrap items-center gap-1.5 text-caption text-ink-soft">
	{#if repo.language}<span class="mr-1">{repo.language}</span>{/if}
	{#if repo.private}<span class="chip">{m.integration_repo_private()}</span>{/if}
	{#if repo.fork}<span class="chip">{m.integration_repo_fork()}</span>{/if}
	{#if repo.missingSince}<span class="chip">{m.integration_repo_missing()}</span>{/if}
	{#if repo.commitsRefused}<span class="chip-attention">{m.integration_repo_refused()}</span>{/if}
</p>
<div class="flex flex-wrap gap-x-5">
	<label class="choice">
		<input
			type="checkbox"
			checked={repo.inTimeline}
			aria-disabled={action.pending}
			aria-describedby="{id}-name"
			onclick={(event) => toggle(event, { inTimeline: !repo.inTimeline })}
		/>
		{m.integration_repo_timeline()}
	</label>
	<label class="choice">
		<input
			type="checkbox"
			checked={repo.portfolioCandidate}
			aria-disabled={action.pending}
			aria-describedby="{id}-name"
			onclick={(event) => toggle(event, { portfolioCandidate: !repo.portfolioCandidate })}
		/>
		{m.integration_repo_portfolio()}
	</label>
</div>
{#if off}
	<p class="text-caption text-ink-soft">
		{off === 'private' ? m.integration_repo_private_off() : m.integration_repo_fork_off()}
	</p>
{/if}
<p role="alert" class="text-destructive">{action.error ? errorText(action.error) : ''}</p>

<style>
	.name {
		display: flex;
		align-items: center;
		min-height: 2.75rem;
		font-weight: 600;
		overflow-wrap: anywhere;
	}
	@media (hover: hover) and (pointer: fine) {
		.name:hover {
			text-decoration: underline;
			text-underline-offset: 4px;
		}
	}
</style>

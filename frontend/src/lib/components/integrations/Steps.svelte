<script lang="ts">
	import type { Provider } from '#lib/integrations/status.js';
	import { m } from '#lib/paraglide/messages.js';

	let { provider }: { provider: Provider } = $props();

	type Step = { text: string; link?: string };

	const steps: Step[] = $derived(
		{
			github: () => [
				{
					text: m.integration_github_step_link(),
					link: 'https://github.com/settings/personal-access-tokens/new'
				},
				{ text: m.integration_github_step_owner() },
				{ text: m.integration_github_step_repos() },
				{ text: m.integration_github_step_permissions() },
				{ text: m.integration_github_step_paste() }
			],
			wakatime: () => [
				{ text: m.integration_wakatime_step_link(), link: 'https://wakatime.com/oauth' },
				{ text: m.integration_wakatime_step_scope() },
				{ text: m.integration_wakatime_step_paste() }
			],
			obsidian: () => [
				{ text: m.obsidian_step_repo(), link: 'https://github.com/new' },
				{
					text: m.obsidian_step_token(),
					link: 'https://github.com/settings/personal-access-tokens/new'
				},
				{ text: m.obsidian_step_only() },
				{ text: m.obsidian_step_permissions() },
				{ text: m.obsidian_step_paste() }
			]
		}[provider]()
	);
</script>

<h3 class="mt-3 font-bold">{m.integration_steps()}</h3>
<ol class="mb-3 list-decimal pl-5">
	{#each steps as step (step.text)}
		<li>
			{#if step.link}
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
				<a class="link" href={step.link} target="_blank" rel="noopener noreferrer">
					{step.text}
					<span class="sr-only">{m.integration_new_tab()}</span>
				</a>
			{:else}
				{step.text}
			{/if}
		</li>
	{/each}
</ol>
{#if provider === 'obsidian'}
	<p class="mb-3 text-ink-soft">{m.obsidian_second_token()}</p>
{/if}

<style>
	/* Padding of an inline element widens the touch area without moving a line. */
	.link {
		padding-block: 0.625rem;
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 4px;
	}
</style>

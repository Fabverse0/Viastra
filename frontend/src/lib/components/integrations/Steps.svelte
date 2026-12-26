<script lang="ts">
	import type { Provider } from '#lib/integrations/status.js';
	import { m } from '#lib/paraglide/messages.js';

	let { provider }: { provider: Provider } = $props();

	const guide = $derived(
		provider === 'github'
			? {
					link: 'https://github.com/settings/personal-access-tokens/new',
					linkText: m.integration_github_step_link(),
					steps: [
						m.integration_github_step_owner(),
						m.integration_github_step_repos(),
						m.integration_github_step_permissions(),
						m.integration_github_step_paste()
					]
				}
			: {
					link: 'https://wakatime.com/oauth',
					linkText: m.integration_wakatime_step_link(),
					steps: [m.integration_wakatime_step_scope(), m.integration_wakatime_step_paste()]
				}
	);
</script>

<h3 class="mt-3 font-bold">{m.integration_steps()}</h3>
<ol class="mb-3 list-decimal pl-5">
	<li>
		<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
		<a class="link" href={guide.link} target="_blank" rel="noopener noreferrer">
			{guide.linkText}
			<span class="sr-only">{m.integration_new_tab()}</span>
		</a>
	</li>
	{#each guide.steps as step (step)}
		<li>{step}</li>
	{/each}
</ol>

<style>
	/* 44px to touch without moving the lines apart. */
	.link {
		display: inline-block;
		padding-block: 0.625rem;
		margin-block: -0.375rem;
		font-weight: 600;
		text-decoration: underline;
		text-underline-offset: 4px;
	}
</style>

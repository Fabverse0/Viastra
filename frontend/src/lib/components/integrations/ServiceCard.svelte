<script lang="ts">
	import type { Snippet } from 'svelte';
	import {
		connectGitHub,
		connectWakaTime,
		disconnectIntegration,
		listIntegrations
	} from '#lib/api/integrations.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import { Action, type Loaded, type Resource } from '#lib/data/resource.svelte.js';
	import {
		connectText,
		neverSynced,
		notSetUp,
		reasonText,
		serviceNames,
		stateOf,
		type Provider
	} from '#lib/integrations/status.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import Steps from './Steps.svelte';

	let {
		provider,
		services,
		children: below
	}: {
		provider: Provider;
		services: Resource<Awaited<ReturnType<typeof listIntegrations>>>;
		/** What the service adds below its connection. */
		children?: Snippet<[connected: boolean]>;
	} = $props();

	const id = $props.id();
	const service = $derived(serviceNames[provider]);
	const action = new Action();
	// Only held until it is sent. It is never put anywhere else.
	let token = $state('');
	let message = $state('');
	let connecting = $state(false);
	const date = new Intl.DateTimeFormat(getLocale(), { dateStyle: 'medium', timeStyle: 'short' });
	const states = {
		off: [m.integration_state_off, 'chip'],
		connected: [m.integration_state_on, 'chip'],
		needs_reconnect: [m.integration_state_reconnect, 'chip-attention']
	} as const;

	async function connect(event: SubmitEvent) {
		event.preventDefault();
		if (action.pending) return;
		const sent = token.trim();
		token = '';
		message = '';
		connecting = true;
		const send = provider === 'github' ? connectGitHub : connectWakaTime;
		if (await action.run(() => send(sent))) {
			message = m.integration_connected({ service });
		}
	}

	async function disconnect() {
		const question =
			provider === 'github'
				? m.integration_github_disconnect_confirm()
				: m.integration_wakatime_disconnect_confirm();
		if (action.pending || !confirm(question)) return;
		message = '';
		connecting = false;
		if (await action.run(() => disconnectIntegration(provider))) {
			message = m.integration_disconnected({ service });
		}
	}
</script>

<section class="card min-w-0" aria-labelledby="{id}-title">
	<h2 id="{id}-title" class="text-heading">{service}</h2>
	<p class="mb-3 text-ink-soft">
		{provider === 'github' ? m.integration_github_about() : m.integration_wakatime_about()}
	</p>
	<Loadable resource={services}>
		{#snippet children({ integrations, available }: Loaded<typeof services>)}
			{const item = $derived(integrations.find((found) => found.provider === provider))}
			{const state = $derived(stateOf(item))}
			{const usable = $derived(available && !notSetUp(action.error))}
			<p><span class={states[state][1]}>{states[state][0]()}</span></p>
			{#if item && state !== 'off'}
				{#if item.reason}
					<p class="mt-2 font-semibold">{reasonText(provider, item.reason)}</p>
				{/if}
				{#if item.account}
					<p class="mt-2">{m.integration_account({ name: item.account })}</p>
				{/if}
				<p class="text-caption text-ink-soft">
					{item.lastSyncedAt
						? m.integration_synced({ time: date.format(new Date(item.lastSyncedAt)) })
						: m.integration_not_synced()}
					{neverSynced(item, Date.now()) ? m.integration_scheduler() : ''}
				</p>
			{/if}
			{#if !usable}
				<p class="mt-2 text-ink-soft">{m.integration_not_set_up()}</p>
			{:else if state !== 'connected'}
				<Steps {provider} />
				<form class="grid gap-2" onsubmit={connect}>
					<label class="grid gap-1 text-sm font-semibold">
						{provider === 'github' ? m.integration_github_token() : m.integration_wakatime_token()}
						<input
							class="field"
							type="password"
							autocomplete="off"
							autocapitalize="off"
							spellcheck="false"
							required
							readonly={action.pending}
							bind:value={token}
						/>
					</label>
					<button class="button justify-self-start" type="submit" aria-disabled={action.pending}>
						{provider === 'github'
							? m.integration_github_connect()
							: m.integration_wakatime_connect()}
					</button>
				</form>
			{/if}
			<p role="status">
				{action.pending ? (connecting ? m.integration_connecting() : m.saving()) : message}
			</p>
			<p role="alert" class="text-destructive">
				{action.error && !notSetUp(action.error) ? connectText(provider, action.error) : ''}
			</p>
			{#if state !== 'off'}
				<button
					class="button button-quiet -ml-3"
					type="button"
					aria-disabled={action.pending}
					onclick={disconnect}
				>
					{m.integration_disconnect({ service })}
				</button>
			{/if}
			{@render below?.(state !== 'off')}
		{/snippet}
	</Loadable>
</section>

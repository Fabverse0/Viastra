<script lang="ts">
	import type { Snippet } from 'svelte';
	import {
		disconnectIntegration,
		listIntegrations,
		type Integration
	} from '#lib/api/integrations.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import { Action, type Loaded, type Resource } from '#lib/data/resource.svelte.js';
	import {
		connectText,
		needsNewConnection,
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
		send,
		fields,
		onconnected,
		children: below
	}: {
		provider: Provider;
		services: Resource<Awaited<ReturnType<typeof listIntegrations>>>;
		/** Connects with the token and whatever else the service asks for. */
		send: (token: string) => Promise<Integration>;
		/** What the form asks for besides the token. */
		fields?: Snippet<[pending: boolean]>;
		onconnected?: () => void;
		/** What the service adds below its connection, which is undefined without one. */
		children?: Snippet<[item: Integration | undefined]>;
	} = $props();

	const id = $props.id();
	const service = $derived(serviceNames[provider]);
	const action = new Action();
	// Only held until it is sent. It is never put anywhere else.
	let token = $state('');
	let message = $state('');
	// Set when the message is the reason of the connection, which the card shows above.
	let said = $state<Integration['reason']>(null);
	let connecting = $state(false);
	const date = new Intl.DateTimeFormat(getLocale(), { dateStyle: 'medium', timeStyle: 'short' });
	const texts = {
		github: {
			about: m.integration_github_about,
			token: m.integration_github_token,
			connect: m.integration_github_connect,
			disconnect: m.integration_github_disconnect_confirm,
			account: m.integration_account
		},
		wakatime: {
			about: m.integration_wakatime_about,
			token: m.integration_wakatime_token,
			connect: m.integration_wakatime_connect,
			disconnect: m.integration_wakatime_disconnect_confirm,
			account: m.integration_account
		},
		obsidian: {
			about: m.obsidian_about,
			token: m.obsidian_token,
			connect: m.obsidian_connect,
			disconnect: m.obsidian_disconnect_confirm,
			account: m.obsidian_repository_connected
		}
	};
	const text = $derived(texts[provider]);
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
		said = null;
		connecting = true;
		let connected: Integration | undefined;
		if (await action.run(async () => (connected = await send(sent)))) {
			// Connecting can succeed while the first send is stopped.
			said = connected?.reason ?? null;
			message = connected?.reason
				? reasonText(provider, connected.reason)
				: m.integration_connected({ service });
			onconnected?.();
		}
	}

	async function disconnect() {
		if (action.pending || !confirm(text.disconnect())) return;
		message = '';
		said = null;
		connecting = false;
		if (await action.run(() => disconnectIntegration(provider))) {
			message = m.integration_disconnected({ service });
		}
	}
</script>

<section class="card min-w-0" aria-labelledby="{id}-title">
	<h2 id="{id}-title" class="text-heading">{service}</h2>
	<p class="mb-3 text-ink-soft">
		{text.about()}
	</p>
	<Loadable resource={services}>
		{#snippet children({ integrations, available }: Loaded<typeof services>)}
			{const item = $derived(integrations.find((found) => found.provider === provider))}
			{const state = $derived(stateOf(item))}
			{const usable = $derived(available && !notSetUp(action.error))}
			{const stopped = $derived(
				state === 'needs_reconnect' && !needsNewConnection(provider, item?.reason ?? null)
			)}
			<p>
				<span class={states[state][1]}>
					{stopped ? m.obsidian_state_stopped() : states[state][0]()}
				</span>
			</p>
			{#if item && state !== 'off'}
				{#if item.reason}
					<p class="mt-2 font-semibold">{reasonText(provider, item.reason)}</p>
				{/if}
				{#if item.account}
					<p class="mt-2">{text.account({ name: item.account })}</p>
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
			{:else if state === 'off' || (state === 'needs_reconnect' && !stopped)}
				<Steps {provider} />
				<form class="grid gap-2" onsubmit={connect}>
					<label class="grid gap-1 text-sm font-semibold">
						{text.token()}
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
					{@render fields?.(action.pending)}
					<button class="button justify-self-start" type="submit" aria-disabled={action.pending}>
						{text.connect()}
					</button>
				</form>
			{/if}
			<!-- A reason is only read out here, and no longer once the connection has another. -->
			<p role="status" class={{ 'sr-only': !action.pending && said !== null }}>
				{action.pending
					? connecting
						? m.integration_connecting()
						: m.saving()
					: said === null || said === item?.reason
						? message
						: ''}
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
			{@render below?.(state === 'off' ? undefined : item)}
		{/snippet}
	</Loadable>
</section>

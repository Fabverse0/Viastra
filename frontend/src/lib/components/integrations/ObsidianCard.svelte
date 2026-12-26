<script lang="ts">
	import {
		connectObsidian,
		getObsidianSettings,
		listIntegrations,
		patchObsidianSettings,
		syncObsidian,
		type Integration,
		type ObsidianPart,
		type ObsidianSettings
	} from '#lib/api/integrations.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import { Action, useResource, type Loaded, type Resource } from '#lib/data/resource.svelte.js';
	import {
		connectText,
		needsNewConnection,
		reasonText,
		sendOutcome
	} from '#lib/integrations/status.js';
	import { m } from '#lib/paraglide/messages.js';
	import ObsidianFields from './ObsidianFields.svelte';
	import ServiceCard from './ServiceCard.svelte';

	let { services }: { services: Resource<Awaited<ReturnType<typeof listIntegrations>>> } = $props();

	const settings = useResource((signal) => getObsidianSettings({ signal }));
	const action = new Action();
	// What was typed and not saved yet. Null shows what the server has, also after a reload.
	let repository = $state<string | null>(null);
	let draft = $state.raw<{ folder: string; parts: ObsidianPart[] } | null>(null);
	let message = $state('');
	let sending = $state(false);
	// Set when a send stopped. The card shows that reason above, so it is only read out here.
	let stopped = $state(false);

	const chosen = (saved: ObsidianSettings) => draft ?? { folder: saved.folder, parts: saved.parts };

	function change(next: { folder: string; parts: ObsidianPart[] }) {
		draft = next;
		message = '';
		stopped = false;
	}

	function connect(token: string) {
		const saved = settings.data;
		return connectObsidian({
			token,
			repository: (repository ?? saved?.repository ?? '').trim(),
			// The saved choice goes along, because a connection without parts would have none.
			...(saved && chosen(saved))
		});
	}

	async function save() {
		const next = draft;
		if (action.pending || !next) return;
		message = '';
		stopped = false;
		sending = false;
		await action.run(
			() => patchObsidianSettings(next),
			(saved) => {
				settings.data = saved;
				draft = null;
				message = m.obsidian_saved();
			}
		);
	}

	async function send(before: string | null) {
		if (action.pending) return;
		message = '';
		stopped = false;
		sending = true;
		let after: Integration | undefined;
		if (!(await action.run(async () => (after = await syncObsidian()))) || !after) return;
		const outcome = sendOutcome(before, after);
		stopped = outcome === 'stopped';
		message =
			outcome === 'stopped' && after.reason
				? reasonText('obsidian', after.reason)
				: outcome === 'sent'
					? m.obsidian_sent()
					: m.obsidian_unfinished();
	}
</script>

<ServiceCard
	provider="obsidian"
	{services}
	send={connect}
	onconnected={() => {
		repository = null;
		draft = null;
	}}
>
	{#snippet fields(pending: boolean)}
		<Loadable resource={settings}>
			{#snippet children(saved: Loaded<typeof settings>)}
				<div class="grid gap-2">
					<label class="grid gap-1 text-sm font-semibold">
						{m.obsidian_repository()}
						<input
							class="field"
							autocomplete="off"
							autocapitalize="off"
							spellcheck="false"
							required
							readonly={pending}
							value={repository ?? saved.repository}
							oninput={(event) => (repository = event.currentTarget.value)}
						/>
					</label>
					<!-- With a connection the choice is made below, and only there. -->
					{#if services.data?.integrations.every((i) => i.provider !== 'obsidian' || i.status === 'disconnected')}
						<ObsidianFields {...chosen(saved)} {pending} onchange={change} />
					{/if}
				</div>
			{/snippet}
		</Loadable>
	{/snippet}
	{#snippet children(item: Integration | undefined)}
		{#if item}
			<Loadable resource={settings}>
				{#snippet children(saved: Loaded<typeof settings>)}
					<div class="mt-4 grid gap-2">
						{#if saved.parts.length === 0}
							<p class="font-semibold">{m.obsidian_nothing()}</p>
						{/if}
						<ObsidianFields {...chosen(saved)} pending={action.pending} onchange={change} />
						<p class="text-caption text-ink-soft">{m.obsidian_folder_new()}</p>
						{#if draft}
							<p class="font-semibold">{m.obsidian_unsaved()}</p>
						{/if}
						<div class="flex flex-wrap gap-2">
							<button class="button" type="button" aria-disabled={action.pending} onclick={save}>
								{m.obsidian_save()}
							</button>
							<!-- With a refused token, for example, sending can only fail. -->
							{#if item.status === 'connected' || !needsNewConnection('obsidian', item.reason)}
								<button
									class="button"
									type="button"
									aria-disabled={action.pending}
									onclick={() => send(item.lastSyncedAt)}
								>
									{m.obsidian_send()}
								</button>
							{/if}
						</div>
						<p role="status" class={{ 'sr-only': !action.pending && stopped }}>
							{action.pending ? (sending ? m.obsidian_sending() : m.saving()) : message}
						</p>
						<p role="alert" class="text-destructive">
							{action.error ? connectText('obsidian', action.error) : ''}
						</p>
					</div>
				{/snippet}
			</Loadable>
		{/if}
	{/snippet}
</ServiceCard>

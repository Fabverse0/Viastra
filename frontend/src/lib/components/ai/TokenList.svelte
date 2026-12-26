<script lang="ts">
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import { accessProblem, blankAccess, MAX_TOKENS, newToken, tokenState } from '#lib/ai/access.js';
	import { aiErrorText, isUnsure } from '#lib/ai/errors.js';
	import { createAiToken, listAiTokens } from '#lib/api/ai.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import { now } from '#lib/data/clock.svelte.js';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { listAllAreas } from '#lib/goals/areas.js';
	import { m } from '#lib/paraglide/messages.js';
	import AccessFields from './AccessFields.svelte';
	import ConnectGuide from './ConnectGuide.svelte';
	import SecretPanel from './SecretPanel.svelte';
	import TokenRow from './TokenRow.svelte';

	const list = useResource(async (signal) => {
		const [{ tokens }, areas] = await Promise.all([
			listAiTokens({ signal }),
			listAllAreas({ signal })
		]);
		return { tokens, areas };
	});
	const active = $derived(
		(list.data?.tokens ?? []).filter((token) => tokenState(token, now()) === 'active')
	);
	const ended = $derived((list.data?.tokens ?? []).filter((token) => !active.includes(token)));
	const full = $derived(active.length >= MAX_TOKENS);

	const action = new Action();
	/** Outside the dialog, so that closing it does not lose what was chosen. */
	let form = $state(blankAccess());
	let days = $state('');
	let problem = $state('');
	let open = $state(false);
	/** Only here, and only while the dialog that shows it is open. */
	let secret = $state.raw<string>();
	let copied = $state(false);
	let lost = $state(false);
	guardUnsaved(() => form.name.trim() !== '' || (secret !== undefined && !copied));

	function start() {
		if (full) return;
		problem = '';
		action.error = undefined;
		open = true;
	}

	/** Also when the page goes away, because a browser can keep a page to show it again. */
	function forget() {
		if (secret !== undefined && !copied) lost = true;
		secret = undefined;
		copied = false;
	}

	async function create(event: SubmitEvent) {
		event.preventDefault();
		if (action.pending) return;
		const missing = accessProblem(form, days);
		problem = missing
			? { name: m.ai_problem_name, days: m.ai_problem_days, access: m.ai_problem_access }[missing]()
			: '';
		if (missing) return;
		await action.run(
			() => createAiToken(newToken(form, days)),
			(created) => {
				form = blankAccess();
				days = '';
				lost = false;
				// Nobody would see it any more.
				if (open) secret = created.secret;
				else lost = true;
			}
		);
	}
</script>

<svelte:window
	onpagehide={() => {
		forget();
		open = false;
	}}
/>

<div class="grid grid-cols-[minmax(0,1fr)] items-start gap-3.5 lg:grid-cols-12">
	<section class="card lg:col-span-7">
		<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
			<h2 class="text-heading">{m.ai_tokens()}</h2>
			{#if active.length > 0}
				<button type="button" class="button-solid" aria-disabled={full} onclick={start}>
					<PlusIcon weight="bold" size="1.125rem" aria-hidden="true" />
					{m.ai_token_new()}
				</button>
			{/if}
		</div>
		<p class="mt-2 mb-3 max-w-prose text-caption text-ink-soft">{m.ai_tokens_text()}</p>
		<div role="status">
			{#if lost}<p class="mb-3 rounded-block bg-wash p-4">{m.ai_secret_lost()}</p>{/if}
			{#if full}<p class="mb-3 text-caption">{m.ai_token_full()}</p>{/if}
		</div>
		<Loadable resource={list}>
			{#snippet children({ areas }: Loaded<typeof list>)}
				{#if active.length > 0}
					<ul>
						{#each active as token (token.id)}<TokenRow {token} {areas} />{/each}
					</ul>
				{:else}
					<EmptyState text={ended.length > 0 ? m.ai_tokens_none_active() : m.ai_tokens_empty()}>
						<button type="button" class="button-solid" onclick={start}>{m.ai_token_new()}</button>
					</EmptyState>
				{/if}
				{#if ended.length > 0}
					<details class="mt-2 border-t border-hairline pt-1">
						<summary class="min-h-11 py-3 text-caption font-semibold">
							{m.ai_tokens_ended({ count: ended.length })}
						</summary>
						<ul>
							{#each ended as token (token.id)}<TokenRow {token} {areas} />{/each}
						</ul>
					</details>
				{/if}
			{/snippet}
		</Loadable>
	</section>
	<section class="card lg:col-span-5">
		<h2 class="mb-3 text-heading">{m.ai_connect()}</h2>
		<ConnectGuide />
	</section>
</div>

<Dialog
	bind:open
	title={secret === undefined ? m.ai_token_new() : m.ai_secret_title()}
	onclose={forget}
>
	{#snippet children(close)}
		{#if secret !== undefined}
			<SecretPanel {secret} oncopied={() => (copied = true)} {close} />
		{:else}
			<form onsubmit={create}>
				<fieldset disabled={action.pending} class="min-w-0">
					<AccessFields
						bind:form
						bind:days
						areas={(list.data?.areas ?? []).filter(({ archivedAt }) => archivedAt === null)}
					/>
				</fieldset>
				<p role="alert" class="mt-3 text-late empty:hidden">
					{problem ||
						(action.error === undefined
							? ''
							: isUnsure(action.error)
								? m.ai_create_unsure()
								: aiErrorText(action.error))}
				</p>
				<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
					{action.pending ? m.saving() : m.ai_token_new()}
				</button>
			</form>
		{/if}
	{/snippet}
</Dialog>

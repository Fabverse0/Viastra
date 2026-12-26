<script lang="ts">
	import {
		accessChanges,
		accessForm,
		accessProblem,
		isMoneyArea,
		tokenState,
		type AccessForm
	} from '#lib/ai/access.js';
	import { aiErrorText } from '#lib/ai/errors.js';
	import { kindLabels, stateLabels } from '#lib/ai/labels.js';
	import { listAiTokens, patchAiToken, revokeAiToken, type AiToken } from '#lib/api/ai.js';
	import type { Area } from '#lib/api/areas.js';
	import DraftNotice from '#lib/components/DraftNotice.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { now } from '#lib/data/clock.svelte.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatMoment } from '#lib/dates.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import AccessFields from './AccessFields.svelte';
	import Quoted from './Quoted.svelte';

	let { token, areas }: { token: AiToken; areas: Area[] } = $props();

	const action = new Action();
	const draft = useDraft(() => token, accessForm, accessChanges);
	guardUnsaved(() => draft.changed);

	let editing = $state(false);
	let revoking = $state(false);
	let problem = $state('');
	const status = $derived(tokenState(token, now()));
	const active = $derived(status === 'active');
	const nameOf = (id: string) => {
		const area = areas.find((one) => one.id === id);
		return area && areaLabel(area);
	};
	const describeAreas = (ids: string[], withoutArea: boolean) =>
		[...ids.map(nameOf), withoutArea && m.ai_without_area()].filter(Boolean).join(', ');
	const kinds = $derived(accessForm(token).kinds.map((kind) => kindLabels[kind].label()));
	const openAreas = $derived(describeAreas(token.areaIds, token.withoutArea));
	const offered = $derived(
		areas.filter(({ id, archivedAt }) => archivedAt === null || token.areaIds.includes(id))
	);

	function open(which: 'edit' | 'revoke') {
		action.error = undefined;
		problem = '';
		if (which === 'edit') editing = true;
		else revoking = true;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (action.pending || !draft.changed) return;
		const missing = accessProblem(draft.form);
		problem = missing
			? { name: m.ai_problem_name, days: m.ai_problem_days, access: m.ai_problem_access }[missing]()
			: '';
		if (missing) return;
		const { id } = token;
		await draft.save(action, (changes) => patchAiToken(id, changes), {
			fresh: async () => (await listAiTokens()).tokens.find((one) => one.id === id) ?? draft.stored,
			saved: () => {
				if (draft.changed) return;
				editing = false;
				toast.show({ text: m.ai_token_changed() });
			}
		});
	}

	async function revoke() {
		await action.run(
			() => revokeAiToken(token.id),
			() => {
				draft.discard();
				revoking = false;
				toast.show({ text: m.ai_token_revoked() });
			}
		);
	}

	const labels: Record<keyof AccessForm, () => string> = {
		name: m.ai_form_name,
		kinds: m.ai_may_read,
		areaIds: m.ai_in_areas,
		withoutArea: m.ai_form_without_area,
		mayPropose: m.ai_may_propose
	};
	function describe<Field extends keyof AccessForm>(field: Field, value: AccessForm[Field]) {
		if (typeof value === 'boolean') return value ? m.ai_yes() : m.ai_no();
		if (typeof value === 'string') return `“${value}”`;
		const list = value as string[];
		return field === 'kinds'
			? (list as AccessForm['kinds']).map((kind) => kindLabels[kind].label()).join(', ')
			: describeAreas(list, false);
	}
	const hasMoney = $derived(
		areas.some((area) => token.areaIds.includes(area.id) && isMoneyArea(area))
	);
</script>

{#snippet fact(label: string, value: string)}
	<div class="min-w-0">
		<dt class="text-caption text-ink-soft">{label}</dt>
		<dd class="wrap-anywhere">{value}</dd>
	</div>
{/snippet}

<li class="border-b border-hairline py-4 first:pt-1 last:border-b-0 last:pb-1">
	<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5">
		<h3 class="min-w-0 text-task"><Quoted text={token.name} /></h3>
		<span class={active ? 'chip-attention' : 'chip'}>{stateLabels[status]()}</span>
	</div>
	<dl class="mt-2.5 grid gap-x-5 gap-y-2.5 min-[26rem]:grid-cols-2">
		{@render fact(m.ai_may_read(), kinds.join(', ') || m.ai_may_read_none())}
		{@render fact(m.ai_in_areas(), openAreas || m.ai_in_areas_none())}
		{@render fact(m.ai_may_propose(), token.mayPropose ? m.ai_yes() : m.ai_no())}
		{#if token.revokedAt}
			{@render fact(m.ai_revoked_on(), formatMoment(token.revokedAt))}
		{:else}
			{@render fact(active ? m.ai_expires() : m.ai_expired_on(), formatMoment(token.expiresAt))}
		{/if}
		{@render fact(
			m.ai_last_used(),
			token.lastUsedAt ? formatMoment(token.lastUsedAt) : m.ai_never_used()
		)}
	</dl>
	{#if active && (hasMoney || token.kinds.includes('mood'))}
		<p class="mt-2.5 text-caption">{m.ai_open_private()}</p>
	{/if}
	{#if active}
		<div class="mt-3 flex flex-wrap gap-2">
			<button type="button" class="button" onclick={() => open('edit')}>{m.ai_token_edit()}</button>
			<button type="button" class="button-quiet" onclick={() => open('revoke')}>
				{m.ai_token_revoke()}
			</button>
		</div>
	{/if}

	<Dialog bind:open={editing} title={m.ai_token_edit()}>
		<form onsubmit={save}>
			<fieldset disabled={action.pending} class="min-w-0">
				<AccessFields bind:form={draft.form} areas={offered} />
			</fieldset>
			<DraftNotice {draft} {labels} {describe} />
			<p role="alert" class="mt-3 text-late empty:hidden">
				{problem || (action.error === undefined ? '' : aiErrorText(action.error))}
			</p>
			<button class="button-solid mt-5 w-full" aria-disabled={action.pending || !draft.changed}>
				{action.pending ? m.saving() : draft.conflicts.length > 0 ? m.draft_save_mine() : m.save()}
			</button>
		</form>
	</Dialog>
	<Dialog bind:open={revoking} title={m.ai_token_revoke()}>
		{#snippet children(close)}
			<p class="mb-3"><Quoted text={token.name} /></p>
			<p>{m.ai_token_revoke_text()}</p>
			<p role="alert" class="mt-3 text-late empty:hidden">
				{action.error === undefined ? '' : aiErrorText(action.error)}
			</p>
			<div class="mt-5 flex flex-wrap gap-2">
				<button type="button" class="button flex-1" data-autofocus onclick={close}>
					{m.ai_token_keep()}
				</button>
				<button
					type="button"
					class="button-solid flex-1"
					aria-disabled={action.pending}
					onclick={() => void revoke()}
				>
					{m.ai_token_revoke()}
				</button>
			</div>
		{/snippet}
	</Dialog>
</li>

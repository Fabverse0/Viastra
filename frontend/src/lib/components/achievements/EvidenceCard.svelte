<script lang="ts">
	import ArrowDownIcon from 'phosphor-svelte/lib/ArrowDownIcon';
	import ArrowUpIcon from 'phosphor-svelte/lib/ArrowUpIcon';
	import PencilSimpleIcon from 'phosphor-svelte/lib/PencilSimpleIcon';
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import {
		getAchievement,
		type Achievement,
		type EvidenceLink,
		type PatchAchievementInput
	} from '#lib/api/achievements.js';
	import {
		addLink,
		isTooLong,
		linkHref,
		MAX_LINKS,
		moveLink,
		newLink,
		removeLink,
		replaceLink,
		siteName,
		withKeys,
		type Place
	} from '#lib/achievements/evidence.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';

	let {
		achievement,
		send
	}: {
		achievement: Achievement;
		/** Saves changes, and shows the answer. */
		send: (changes: PatchAchievementInput) => Promise<Achievement>;
	} = $props();

	type Shown = Place & { key: string };
	const NEW = '';
	const blank: EvidenceLink = { label: '', url: '' };

	const id = $props.id();
	const action = new Action();
	const links = $derived(withKeys(achievement.evidence));
	const full = $derived(links.length >= MAX_LINKS);
	/** What was typed for a new link and for each link, so that closing the dialog loses nothing. */
	let forms = $state<Record<string, EvidenceLink>>({});
	let editing = $state(false);
	let chosen = $state.raw<Shown>();
	let sorting = $state(false);
	let problem = $state('');
	let announcement = $state('');

	const key = $derived(chosen?.key ?? NEW);
	const form = $derived(forms[key]);
	const differs = (one: EvidenceLink | undefined, other: EvidenceLink) =>
		!!one && (one.label.trim() !== other.label || one.url.trim() !== other.url);
	guardUnsaved(
		() => differs(forms[NEW], blank) || links.some((shown) => differs(forms[shown.key], shown.link))
	);

	function edit(shown?: Shown) {
		if (action.pending) return;
		chosen = shown;
		forms[shown?.key ?? NEW] ??= { ...(shown?.link ?? blank) };
		problem = '';
		action.error = undefined;
		editing = true;
	}

	/** Works on the newest list, because the whole list is replaced. */
	async function change(
		work: (list: EvidenceLink[]) => EvidenceLink[] | undefined,
		refused: () => string,
		saved?: (answer: Achievement) => void
	) {
		const { id } = achievement;
		problem = '';
		let answer: Achievement | undefined;
		await action.run(
			async () => {
				const evidence = work((await getAchievement(id)).evidence);
				if (evidence) answer = await send({ evidence });
				else problem = refused();
			},
			() => answer && saved?.(answer)
		);
	}

	/** The link is gone, but what was typed for it can still become a new one. */
	function keepTyped(used: string, { link }: Place) {
		if (differs(forms[used], link) && !differs(forms[NEW], blank)) {
			forms[NEW] = forms[used];
			delete forms[used];
			chosen = undefined;
		}
		return m.achievement_link_gone();
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!form) return;
		const link = newLink(form);
		if (!link) {
			problem = isTooLong(form.url) ? m.achievement_link_too_long() : m.achievement_link_invalid();
			document.getElementById(`${id}-url`)?.focus();
			return;
		}
		const place = chosen;
		const used = key;
		await change(
			(list) => (place ? replaceLink(list, place, link) : addLink(list, link)),
			place ? () => keepTyped(used, place) : m.achievement_link_full,
			() => {
				delete forms[used];
				editing = false;
			}
		);
	}

	async function remove() {
		const place = chosen;
		if (!place) return;
		const { id } = achievement;
		await change(
			(list) => removeLink(list, place),
			m.achievement_link_gone,
			() => {
				delete forms[place.key];
				editing = false;
				toast.show({
					text: m.achievement_link_removed({ label: place.link.label }),
					undo: () => putBack(id, place)
				});
			}
		);
	}

	async function putBack(id: string, { link, index }: Place) {
		const { evidence } = await getAchievement(id);
		if (evidence.length >= MAX_LINKS) {
			toast.show({ text: m.achievement_link_full() });
			return;
		}
		await send({ evidence: evidence.toSpliced(index, 0, link) });
		await refreshAll();
	}

	async function move(place: Shown, by: number) {
		const to = place.index + by;
		if (action.pending || to < 0 || to >= links.length) return;
		announcement = '';
		const { label } = place.link;
		await change(
			(list) => moveLink(list, place, by),
			m.achievement_link_gone,
			({ evidence }) => {
				announcement = m.achievement_link_moved({
					label,
					position: to + 1,
					total: evidence.length
				});
			}
		);
	}
</script>

{#snippet moveButton(shown: Shown, by: number, label: string, atEnd: boolean)}
	<button
		type="button"
		class="icon-button"
		aria-label={label}
		aria-disabled={action.pending || atEnd}
		onclick={() => void move(shown, by)}
	>
		{#if by < 0}
			<ArrowUpIcon weight="bold" size="1.25rem" aria-hidden="true" />
		{:else}
			<ArrowDownIcon weight="bold" size="1.25rem" aria-hidden="true" />
		{/if}
	</button>
{/snippet}

<section class="card" aria-labelledby={id}>
	<h2 {id} class="text-heading">{m.achievement_evidence()}</h2>
	<ul class="my-2">
		{#each links as shown (shown.key)}
			{const { link, index } = $derived(shown)}
			{const { label } = $derived(link)}
			{const href = $derived(linkHref(link.url))}
			<li class="flex items-center gap-2 py-1.5">
				<div class="min-w-0 flex-1">
					{#if href}
						<!-- An address outside the app. linkHref lets only http and https through. -->
						<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
						<a class="group block min-h-11" {href} target="_blank" rel="noopener noreferrer">
							<span
								class="block font-semibold wrap-anywhere underline decoration-line underline-offset-4 pointer-fine:group-hover:decoration-ink"
							>
								{label}
							</span>
							<span class="block text-caption wrap-anywhere text-ink-soft">{siteName(href)}</span>
							<span class="sr-only">{m.achievement_link_new_tab()}</span>
						</a>
					{:else}
						<p class="font-semibold wrap-anywhere">{label}</p>
						<p class="text-caption wrap-anywhere text-ink-soft">{link.url}</p>
					{/if}
				</div>
				{#if sorting && links.length > 1}
					{@render moveButton(shown, -1, m.achievement_link_up({ label }), index === 0)}
					{@render moveButton(
						shown,
						1,
						m.achievement_link_down({ label }),
						index === links.length - 1
					)}
				{:else}
					<button
						type="button"
						class="icon-button"
						aria-label={m.achievement_link_edit_named({ label })}
						onclick={() => edit(shown)}
					>
						<PencilSimpleIcon weight="bold" size="1.25rem" aria-hidden="true" />
					</button>
				{/if}
			</li>
		{:else}
			<li class="pb-2 text-ink-soft">{m.achievement_evidence_empty()}</li>
		{/each}
	</ul>
	<div class="flex flex-wrap gap-2">
		{#if full}
			<p class="w-full text-caption text-ink-soft">{m.achievement_link_full()}</p>
		{:else}
			<button type="button" class="button" onclick={() => edit()}>
				<PlusIcon weight="bold" size="1.125rem" aria-hidden="true" />
				{m.achievement_link_add()}
			</button>
		{/if}
		{#if links.length > 1}
			<button
				type="button"
				class="button"
				aria-pressed={sorting}
				onclick={() => (sorting = !sorting)}
			>
				{sorting ? m.achievement_link_sort_done() : m.achievement_link_sort()}
			</button>
		{/if}
	</div>
	<p class="sr-only" role="status">{announcement}</p>
	{#if !editing}
		<ErrorNote error={action.error} />
		<div role="alert">
			{#if problem}<p class="mt-2 text-late">{problem}</p>{/if}
		</div>
	{/if}

	<!-- In the section, so that focus finds its heading when the link that opened it is gone. -->
	<Dialog
		bind:open={editing}
		title={chosen ? m.achievement_link_edit() : m.achievement_link_add()}
		onclose={() => (problem = '')}
	>
		{#if form}
			<form onsubmit={save} novalidate>
				<fieldset disabled={action.pending} class="min-w-0 space-y-4" data-autofocus>
					<div>
						<label for="{id}-url" class="mb-1.5 block text-sm font-semibold">
							{m.achievement_link_url()}
						</label>
						<input
							id="{id}-url"
							class="field"
							inputmode="url"
							autocapitalize="none"
							autocorrect="off"
							autocomplete="off"
							spellcheck="false"
							placeholder="https://"
							aria-invalid={problem !== ''}
							aria-describedby="{id}-problem"
							bind:value={forms[key].url}
						/>
					</div>
					<div>
						<label for="{id}-label" class="mb-1.5 block text-sm font-semibold">
							{m.achievement_link_label()}
						</label>
						<input
							id="{id}-label"
							class="field"
							autocomplete="off"
							maxlength="100"
							bind:value={forms[key].label}
						/>
					</div>
				</fieldset>
				<div id="{id}-problem" role="alert">
					{#if problem}<p class="mt-3 text-late">{problem}</p>{/if}
				</div>
				<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
					{action.pending ? m.saving() : chosen ? m.save() : m.achievement_link_add()}
				</button>
			</form>
			<ErrorNote error={action.error} />
			{#if chosen}
				<div class="mt-5 border-t border-hairline pt-5">
					<button
						type="button"
						class="button"
						aria-disabled={action.pending}
						onclick={() => void remove()}
					>
						{m.achievement_link_remove()}
					</button>
				</div>
			{/if}
		{/if}
	</Dialog>
</section>

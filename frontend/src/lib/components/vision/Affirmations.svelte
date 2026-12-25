<script lang="ts">
	import {
		createAffirmation,
		getTodaysAffirmation,
		listAffirmations,
		patchAffirmation,
		type Affirmation
	} from '#lib/api/manifesting.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import { watchRows, withKept } from '#lib/data/kept.js';
	import { Action, useResource, type Loaded, type Resource } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import AffirmationField from './AffirmationField.svelte';
	import AffirmationRow from './AffirmationRow.svelte';
	import Archive from './Archive.svelte';
	import VisionError from './VisionError.svelte';

	let { adding = $bindable(false) }: { adding?: boolean } = $props();

	type Shown = { today: Affirmation | null; items: Affirmation[] };

	/** Longer texts would fill a phone at the largest size. */
	const SHORT = 120;

	const isKept = watchRows();
	const list: Resource<Shown> = useResource(async (signal) => {
		const [{ affirmation }, { affirmations }] = await Promise.all([
			getTodaysAffirmation({ signal }),
			listAffirmations({}, { signal })
		]);
		return { today: affirmation, items: withKept(list.data?.items ?? [], affirmations, isKept) };
	});

	const action = new Action();
	// Outside the dialog, so that closing it does not lose what was typed.
	let form = $state({ content: '' });
	guardUnsaved(() => form.content.trim() !== '');

	/** Shows the answer right away, because loading the list again may fail. */
	function accept(answer: Affirmation) {
		if (!list.data) return;
		const { today, items } = list.data;
		list.data = {
			today: today?.id === answer.id && answer.archivedAt === null ? answer : today,
			items: items
				.map((item) => (item.id === answer.id ? answer : item))
				.filter(({ archivedAt }) => archivedAt === null)
		};
	}

	async function add(event: SubmitEvent) {
		event.preventDefault();
		await action.run(
			() => createAffirmation({ content: form.content.trim() }),
			(added) => {
				if (list.data) list.data = { ...list.data, items: [added, ...list.data.items] };
				form = { content: '' };
				adding = false;
				toast.show({ text: m.affirmation_added() });
			}
		);
	}
</script>

<Loadable resource={list}>
	{#snippet children({ today, items }: Loaded<typeof list>)}
		{#if items.length === 0}
			<div class="card">
				<EmptyState text={m.affirmation_empty()}>
					<button type="button" class="button" onclick={() => (adding = true)}>
						{m.affirmation_add()}
					</button>
				</EmptyState>
			</div>
		{:else}
			<div class="grid gap-3.5" aria-busy={list.loading}>
				{#if today}
					<section class="card md:py-10">
						<h2 class="text-caption font-semibold text-ink-soft">{m.affirmation_today()}</h2>
						<p
							class={[
								'mt-3 max-w-[24ch] text-pretty wrap-anywhere whitespace-pre-line',
								today.content.length <= SHORT ? 'text-greeting' : 'max-w-prose text-group'
							]}
						>
							{today.content}
						</p>
						<p class="mt-5 max-w-prose text-caption text-ink-soft">{m.affirmation_turns()}</p>
					</section>
				{/if}
				<section class="card">
					<h2 class="mb-1 text-heading">{m.affirmation_all()}</h2>
					<ul>
						{#each items as affirmation (affirmation.id)}
							<AffirmationRow {affirmation} today={affirmation.id === today?.id} {accept} />
						{/each}
					</ul>
				</section>
			</div>
		{/if}
	{/snippet}
</Loadable>

<Archive
	load={async (signal: AbortSignal) =>
		(await listAffirmations({ archived: true }, { signal })).affirmations}
	restore={(id: string) => patchAffirmation(id, { archived: false })}
	name={({ content }: Affirmation) => content}
>
	{#snippet row({ content }: Affirmation)}
		<p class="py-2 whitespace-pre-line">{content}</p>
	{/snippet}
</Archive>

<Dialog bind:open={adding} title={m.affirmation_add()}>
	<form onsubmit={add}>
		<fieldset disabled={action.pending} class="min-w-0" data-autofocus>
			<AffirmationField bind:form />
		</fieldset>
		<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
			{action.pending ? m.saving() : m.affirmation_add()}
		</button>
		<VisionError error={action.error} />
	</form>
</Dialog>

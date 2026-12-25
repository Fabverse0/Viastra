<script lang="ts" generics="Form">
	import type { Draft } from '#lib/data/draft.svelte.js';
	import { rememberFocus } from '#lib/data/focus.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';

	let {
		draft,
		labels,
		describe
	}: {
		draft: Pick<
			Draft<unknown, Form, object>,
			'restored' | 'changed' | 'conflicts' | 'other' | 'takeOther' | 'discard'
		>;
		/** The name of each field, as the form shows it. */
		labels: Record<keyof Form, () => string>;
		/** The stored value of a field, in words. */
		describe: <Field extends keyof Form>(field: Field, value: Form[Field]) => string;
	} = $props();

	async function act(change: () => void) {
		// The button goes away with what it was about.
		const restoreFocus = rememberFocus();
		change();
		await restoreFocus();
	}

	function discard() {
		const undo = draft.discard();
		toast.show({ text: m.draft_discarded(), undo });
	}
</script>

<div role="status">
	{#if draft.restored && draft.changed}
		<p class="mt-4 text-caption text-muted-foreground">
			{m.draft_restored()}
			<button type="button" class="button-quiet px-1!" onclick={() => act(discard)}>
				{m.draft_discard()}
			</button>
		</p>
	{/if}
	{#if draft.conflicts.length > 0}
		<div class="mt-4 rounded-block bg-wash p-4">
			<p class="font-semibold">{m.draft_conflict()}</p>
			<p class="mt-1 text-caption text-muted-foreground">{m.draft_conflict_hint()}</p>
			{#each draft.conflicts as field (field)}
				<div class="mt-3 border-t border-hairline pt-3">
					<p class="text-caption font-semibold">{labels[field]()}</p>
					<p class="max-h-60 overflow-y-auto wrap-anywhere whitespace-pre-wrap">
						{describe(field, draft.other(field)) || m.draft_empty()}
					</p>
					<button
						type="button"
						class="button mt-2"
						onclick={() => act(() => draft.takeOther(field))}
					>
						{m.draft_take_other()}<span class="sr-only">: {labels[field]()}</span>
					</button>
				</div>
			{/each}
		</div>
	{/if}
</div>

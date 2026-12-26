<script lang="ts">
	import type { Achievement } from '#lib/api/achievements.js';
	import { copyText, MAX_POST, postText } from '#lib/achievements/post.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import type { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { formatDate } from '#lib/dates.js';
	import { formatNumber } from '#lib/numbers.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		achievement,
		today,
		action,
		mark
	}: {
		achievement: Achievement;
		today: string;
		/** Runs `mark`. */
		action: Action;
		/** Stores the day of the post. */
		mark: (postedOn: string) => Promise<boolean>;
	} = $props();

	const id = $props.id();
	const built = $derived(postText(achievement));
	let open = $state(false);
	/** The text with changes. Outside the dialog, so that closing it does not lose them. */
	let typed = $state<string>();
	/** What the last reset gave up. */
	let replaced = $state<string>();
	let copied = $state<string>();
	let byHand = $state(false);
	const text = $derived(typed ?? built);
	const changed = $derived(text !== built);
	guardUnsaved(() => changed && text !== copied);

	function show() {
		// Left over from the buttons on the page, which share the action.
		action.error = undefined;
		open = true;
	}

	function write(value: string) {
		// Text without changes keeps following the achievement.
		typed = value === built ? undefined : value;
		replaced = undefined;
	}

	async function copy() {
		const field = document.getElementById(`${id}-text`) as HTMLTextAreaElement;
		const sent = text;
		byHand = !(await copyText(sent, field));
		copied = sent;
	}

	async function posted() {
		if (await mark(today)) open = false;
	}
</script>

<button type="button" class="button-solid" onclick={show}>
	{m.achievement_draft()}
</button>
<Dialog
	bind:open
	title={m.achievement_draft()}
	onclose={() => (copied = changed ? copied : undefined)}
>
	<p class="mb-4 text-caption text-ink-soft">{m.achievement_draft_hint()}</p>
	<label for="{id}-text" class="mb-1.5 block text-sm font-semibold">
		{m.achievement_draft_text()}
	</label>
	<textarea
		id="{id}-text"
		class="field max-h-[45dvh] min-h-48 leading-relaxed"
		rows="8"
		bind:value={() => text, write}></textarea>
	{#if text.length > MAX_POST}
		<p class="mt-2 text-caption text-late">
			{m.achievement_draft_long({
				count: formatNumber(text.length),
				limit: formatNumber(MAX_POST)
			})}
		</p>
	{/if}
	<div class="mt-4 flex flex-wrap gap-2">
		<button
			type="button"
			class="button-solid flex-1"
			aria-disabled={!text.trim()}
			onclick={() => text.trim() && void copy()}
		>
			{m.achievement_draft_copy()}
		</button>
		{#if changed || replaced !== undefined}
			<button
				type="button"
				class="button"
				onclick={() => {
					[typed, replaced] = changed ? [undefined, text] : [replaced, undefined];
				}}
			>
				{changed ? m.achievement_draft_reset() : m.achievement_draft_restore()}
			</button>
		{/if}
	</div>
	<p role="status" class="mt-3 empty:hidden">
		{#if copied === text}
			{byHand ? m.achievement_draft_manual() : m.achievement_draft_copied()}
			{#if achievement.linkedinPostedOn}
				{m.achievement_posted({ date: formatDate(achievement.linkedinPostedOn) })}
			{/if}
		{/if}
	</p>
	{#if copied !== undefined && !achievement.linkedinPostedOn}
		<button
			type="button"
			class="button mt-3"
			aria-disabled={action.pending}
			onclick={() => void posted()}
		>
			{m.achievement_post_today()}
		</button>
	{/if}
	<ErrorNote error={action.error} />
</Dialog>

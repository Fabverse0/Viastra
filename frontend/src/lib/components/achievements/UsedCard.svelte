<script lang="ts">
	import type { Achievement } from '#lib/api/achievements.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import type { Action } from '#lib/data/resource.svelte.js';
	import { formatDate } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import UsedSwitch from './UsedSwitch.svelte';

	let {
		achievement,
		today,
		accept,
		action,
		mark
	}: {
		achievement: Achievement;
		today: string;
		/** Shows the answer of the server. */
		accept: (answer: Achievement) => void;
		/** Runs `mark`. */
		action: Action;
		/** Stores the day of the post, or that there is none. */
		mark: (postedOn: string | null) => Promise<boolean>;
	} = $props();

	const id = $props.id();
	const posted = $derived(achievement.linkedinPostedOn);
	let choosing = $state(false);
	let toggle = $state<HTMLButtonElement>();
	/** Undefined until someone chooses a date. */
	let typed = $state<string>();
	const date = $derived(typed ?? posted ?? today);
	const lastDay = $derived(posted && posted > today ? posted : today);

	async function save(event: SubmitEvent) {
		event.preventDefault();
		const form = event.currentTarget as HTMLFormElement;
		if (date !== posted && !(await mark(date))) return;
		typed = undefined;
		// The form is about to be hidden, with the focus in it.
		if (form.contains(document.activeElement)) toggle?.focus();
		choosing = false;
	}
</script>

<section class="card" aria-labelledby="{id}-heading">
	<h2 id="{id}-heading" class="mb-1 text-heading">{m.achievement_used()}</h2>
	<UsedSwitch {achievement} field="inCv" {accept} />
	<UsedSwitch {achievement} field="inPortfolio" {accept} />
	<div class="mt-2 border-t border-hairline pt-4">
		<p role="status">
			{posted ? m.achievement_posted({ date: formatDate(posted) }) : m.achievement_not_posted()}
		</p>
		<div class="mt-3 flex flex-wrap gap-2">
			{#if !posted}
				<button
					type="button"
					class="button"
					aria-disabled={action.pending}
					onclick={() => void mark(today)}
				>
					{m.achievement_post_today()}
				</button>
			{/if}
			<button
				type="button"
				class="button"
				bind:this={toggle}
				aria-expanded={choosing}
				aria-controls="{id}-form"
				onclick={() => (choosing = !choosing)}
			>
				{posted ? m.achievement_post_change() : m.achievement_post_other()}
			</button>
			{#if posted}
				<button
					type="button"
					class="button"
					aria-disabled={action.pending}
					onclick={() => void mark(null)}
				>
					{m.achievement_post_clear()}
				</button>
			{/if}
		</div>
		<form id="{id}-form" hidden={!choosing} class="mt-4" onsubmit={save}>
			<label for="{id}-date" class="mb-1.5 block text-sm font-semibold">
				{m.achievement_post_date()}
			</label>
			<div class="flex flex-wrap gap-2">
				<input
					id="{id}-date"
					type="date"
					class="field flex-[1_1_10rem]"
					max={lastDay}
					required
					readonly={action.pending}
					bind:value={() => date, (value) => (typed = value)}
				/>
				<button class="button" aria-disabled={action.pending}>{m.achievement_post_save()}</button>
			</div>
		</form>
		<ErrorNote error={action.error} />
	</div>
</section>

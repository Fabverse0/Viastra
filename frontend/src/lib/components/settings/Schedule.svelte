<script lang="ts">
	import { patchNotificationSettings, type NotificationSettings } from '#lib/api/notifications.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { schedule, schedulePatch, deliveryWarning } from '#lib/settings/preferences.js';
	import { settingsError } from '#lib/settings/labels.js';
	let { settings }: { settings: NotificationSettings } = $props();
	const draft = useDraft(() => settings, schedule, schedulePatch);
	const form = $derived(draft.form);
	const quiet = $derived(form.quiet ? { start: form.start, end: form.end } : null);
	const invalid = $derived(form.quiet && form.start === form.end);
	const action = new Action();
	let saved = $state(false);
	export function dirty() {
		return draft.changed;
	}
	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (invalid || action.pending) return;
		saved = false;
		saved = await draft.save(action, patchNotificationSettings);
	}
</script>

{#snippet warning(time: string)}
	{@const message = invalid ? undefined : deliveryWarning(time, quiet)}
	{#if message}<p class="text-ink-soft text-sm">
			{message === 'quiet' ? m.reminder_in_quiet() : m.reminder_short()}
		</p>{/if}
{/snippet}

<form
	class="grid gap-3"
	onsubmit={save}
	oninput={() => {
		saved = false;
		action.error = undefined;
	}}
>
	<fieldset class="grid min-w-0 gap-3" disabled={action.pending}>
		<label class="choice">
			<input type="checkbox" bind:checked={form.quiet} />{m.reminder_quiet()}
		</label>
		{#if form.quiet}
			<div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,9rem),1fr))] gap-3">
				<label class="grid min-w-0 gap-1 text-sm font-semibold">
					{m.reminder_start()}<input type="time" class="field" required bind:value={form.start} />
				</label>
				<label class="grid min-w-0 gap-1 text-sm font-semibold">
					{m.reminder_end()}<input type="time" class="field" required bind:value={form.end} />
				</label>
			</div>
			{#if invalid}<p class="text-destructive" role="alert">{m.reminder_same()}</p>{/if}
		{/if}
		<label class="grid min-w-0 gap-1 text-sm font-semibold">
			{m.reminder_check()}<input type="time" class="field" required bind:value={form.checkInTime} />
		</label>
		{@render warning(form.checkInTime)}
		<label class="choice">
			<input type="checkbox" bind:checked={form.morning} />{m.reminder_morning()}
		</label>
		{#if form.morning}
			<label class="grid min-w-0 gap-1 text-sm font-semibold">
				{m.reminder_at()}<input type="time" class="field" required bind:value={form.summary} />
			</label>
			{@render warning(form.summary)}
		{/if}
	</fieldset>
	<button
		type="submit"
		class="button button-solid justify-self-start"
		aria-disabled={action.pending || invalid}
	>
		{action.pending ? m.saving() : m.reminder_save()}
	</button>
	<p role="status">{saved && !draft.changed ? m.reminder_saved() : ''}</p>
	<p role="alert" class="text-destructive">{action.error ? settingsError(action.error) : ''}</p>
</form>

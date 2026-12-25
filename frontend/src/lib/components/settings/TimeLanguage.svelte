<script lang="ts">
	import { onMount } from 'svelte';
	import { patchCurrentUser, type User, type PatchProfileInput } from '#lib/api/auth.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { searchZones, timeZones } from '#lib/settings/preferences.js';
	import { settingsError } from '#lib/settings/labels.js';

	const SHOWN = 8;

	let {
		user,
		canSwitch,
		switchTo,
		onsaved,
		justSaved
	}: {
		user: User;
		canSwitch: () => boolean;
		switchTo: (locale: string) => void;
		/** The account changed, and the page does not load anew by itself. */
		onsaved: () => void;
		justSaved: boolean;
	} = $props();
	const device = Intl.DateTimeFormat().resolvedOptions().timeZone;
	const zones = $derived(timeZones(device, user.timeZone));
	const action = new Action();
	const draft = useDraft(
		() => user,
		(stored) => ({ timeZone: stored.timeZone }),
		(stored, form): PatchProfileInput =>
			stored.timeZone === form.timeZone ? {} : { timeZone: form.timeZone }
	);
	// The select shows the app's language, so saving only switches it when another one was picked.
	let locale = $state(getLocale());
	let query = $state('');
	let now = $state(Date.now());
	let saved = $derived(justSaved);
	const matches = $derived(searchZones(zones, query));
	const options = $derived(
		query.trim()
			? matches.slice(0, SHOWN)
			: [...new Set([device, user.timeZone, draft.form.timeZone])].filter((zone) =>
					zones.includes(zone)
				)
	);
	const time = $derived(clock(draft.form.timeZone, now));
	onMount(() => {
		const timer = setInterval(() => (now = Date.now()), 10000);
		return () => clearInterval(timer);
	});

	/** Nothing for a saved zone that this browser does not know. */
	function clock(zone: string, at: number) {
		try {
			const text = new Intl.DateTimeFormat(getLocale(), {
				timeZone: zone,
				hourCycle: 'h23',
				hour: '2-digit',
				minute: '2-digit'
			}).format(at);
			return getLocale() === 'id' ? text.replace(':', '.') : text;
		} catch {
			return;
		}
	}

	const zoneName = (zone: string) => zone.replaceAll('_', ' ');

	export function dirty() {
		return draft.changed || locale !== getLocale();
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (action.pending) return;
		const switching = locale !== getLocale();
		if (switching && !canSwitch()) return;
		// The account takes the app's language too, for its notifications.
		const language = locale !== user.locale ? { locale } : {};
		const changed = draft.changed || locale !== user.locale;
		saved = false;
		if (draft.changed) {
			saved = await draft.save(action, (zone) => patchCurrentUser({ ...zone, ...language }));
		} else {
			saved = !changed || (await action.run(() => patchCurrentUser(language)));
		}
		if (!saved) return;
		if (switching) switchTo(locale);
		else if (changed) onsaved();
	}
</script>

<form
	class="grid min-w-0 gap-3"
	onsubmit={save}
	oninput={() => {
		saved = false;
		action.error = undefined;
	}}
>
	<p class="text-ink-soft tabular-nums">
		{time
			? m.settings_clock({ zone: zoneName(draft.form.timeZone), time })
			: m.settings_zone_invalid()}
	</p>
	<fieldset class="grid min-w-0 gap-1" disabled={action.pending}>
		<legend class="sr-only">{m.settings_zone()}</legend>
		<label class="grid gap-1 text-caption">
			{m.settings_zone()}
			<input
				class="field"
				type="search"
				bind:value={query}
				placeholder={m.settings_zone_search()}
				autocomplete="off"
				onkeydown={(e) => {
					if (e.key === 'Enter') e.preventDefault();
				}}
			/>
		</label>
		{#each options as zone (zone)}
			<label class="choice">
				<input type="radio" name="time-zone" value={zone} bind:group={draft.form.timeZone} />
				<span class="min-w-0">
					{zoneName(zone)}
					{#if zone === device}
						<span class="block text-caption text-ink-soft">{m.settings_zone_device()}</span>
					{/if}
				</span>
			</label>
		{/each}
		<p role="status" class="text-caption text-ink-soft">
			{#if query.trim() && !matches.length}{m.settings_zone_none()}
			{:else if matches.length > SHOWN}{m.settings_zone_more()}{/if}
		</p>
	</fieldset>
	<label class="grid gap-1 text-caption">
		{m.settings_language()}
		<select class="field" disabled={action.pending} bind:value={locale}>
			<option value="id" lang="id">{m.settings_id()}</option>
			<option value="en" lang="en">{m.settings_en()}</option>
		</select>
	</label>
	<button type="submit" class="button justify-self-start" aria-disabled={action.pending}>
		{action.pending ? m.saving() : m.settings_save()}
	</button>
	<p role="status">{saved && !dirty() ? m.settings_saved() : ''}</p>
	<p role="alert" class="text-destructive">{action.error ? settingsError(action.error) : ''}</p>
</form>

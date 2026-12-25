<script lang="ts">
	import { onMount } from 'svelte';
	import { patchCurrentUser, type User, type PatchProfileInput } from '#lib/api/auth.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { timeZones } from '#lib/settings/preferences.js';
	import { settingsError } from '#lib/settings/labels.js';

	let {
		user,
		canSwitch,
		switchTo,
		justSaved
	}: {
		user: User;
		canSwitch: () => boolean;
		switchTo: (locale: string) => void;
		justSaved: boolean;
	} = $props();
	const device = Intl.DateTimeFormat().resolvedOptions().timeZone;
	const zones = $derived(timeZones(device, user.timeZone));
	const action = new Action();
	const draft = useDraft(
		() => user,
		profile,
		(stored, form): PatchProfileInput => ({
			...(stored.timeZone !== form.timeZone && { timeZone: form.timeZone }),
			...(stored.locale !== form.locale && { locale: form.locale })
		})
	);
	let now = $state(Date.now());
	let saved = $derived(justSaved);
	const zone = $derived(draft.form.timeZone);
	const valid = $derived(zones.includes(zone));
	const formatter = $derived(
		valid
			? new Intl.DateTimeFormat(getLocale(), {
					timeZone: zone,
					hourCycle: 'h23',
					hour: '2-digit',
					minute: '2-digit'
				})
			: undefined
	);
	onMount(() => {
		const timer = setInterval(() => (now = Date.now()), 10000);
		return () => clearInterval(timer);
	});

	function profile(user: User) {
		return {
			timeZone: user.timeZone,
			locale: user.locale === 'en' ? ('en' as const) : ('id' as const)
		};
	}
	export function dirty() {
		return draft.changed;
	}
	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!valid || action.pending) return;
		if (draft.form.locale !== getLocale() && !canSwitch()) return;
		saved = false;
		if (await draft.save(action, patchCurrentUser)) {
			saved = true;
			if (draft.form.locale !== getLocale()) switchTo(draft.form.locale);
		}
	}
</script>

<form
	class="grid gap-3"
	onsubmit={save}
	oninput={() => {
		saved = false;
		action.error = undefined;
	}}
>
	<label class="grid gap-1 text-sm font-semibold">
		{m.settings_zone()}
		<input
			class="field"
			type="search"
			list="time-zones"
			bind:value={draft.form.timeZone}
			aria-invalid={!valid}
			readonly={action.pending}
			placeholder={m.settings_zone_search()}
			autocomplete="off"
		/>
	</label>
	<datalist id="time-zones">
		{#each zones as name (name)}
			<option value={name} label={name === device ? m.settings_zone_device() : name}></option>
		{/each}
	</datalist>
	<p class="text-ink-soft text-sm font-medium tabular-nums" aria-live="polite">
		{#if formatter}{m.settings_clock({
				time: getLocale() === 'id' ? formatter.format(now).replace(':', '.') : formatter.format(now)
			})}
		{:else}{m.settings_zone_invalid()}{/if}
	</p>
	<label class="grid gap-1 text-sm font-semibold">
		{m.settings_language()}
		<select class="field" disabled={action.pending} bind:value={draft.form.locale}>
			<option value="id" lang="id">{m.settings_id()}</option>
			<option value="en" lang="en">{m.settings_en()}</option>
		</select>
	</label>
	<button
		type="submit"
		class="button button-solid justify-self-start"
		aria-disabled={action.pending || !valid}
	>
		{action.pending ? m.saving() : m.settings_save()}
	</button>
	<p role="status">{saved && !draft.changed ? m.settings_saved() : ''}</p>
	<p role="alert" class="text-destructive">{action.error ? settingsError(action.error) : ''}</p>
</form>

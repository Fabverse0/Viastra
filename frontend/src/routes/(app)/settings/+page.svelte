<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { getCurrentUser, type User } from '#lib/api/auth.js';
	import { request } from '#lib/api/client.js';
	import { getNotificationSettings } from '#lib/api/notifications.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Appearance from '#lib/components/settings/Appearance.svelte';
	import Areas from '#lib/components/settings/Areas.svelte';
	import Backup from '#lib/components/settings/Backup.svelte';
	import Integrations from '#lib/components/integrations/Integrations.svelte';
	import NotionImport from '#lib/components/settings/NotionImport.svelte';
	import TimeLanguage from '#lib/components/settings/TimeLanguage.svelte';
	import Schedule from '#lib/components/settings/Schedule.svelte';
	import PushDevices from '#lib/components/settings/PushDevices.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { leaveAccount } from '#lib/data/sign-out.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { setLocale } from '#lib/paraglide/runtime.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const profile = useResource((signal) => request<User>('/me', { signal }));
	const notifications = useResource((signal) => getNotificationSettings({ signal }));
	// Lint cannot read the types of a .svelte import, so what is used of each is written out.
	let areas: { dirty: () => boolean };
	let time: { dirty: () => boolean };
	let schedule: { dirty: () => boolean };
	let backup: { busy: () => boolean };
	let notion: { busy: () => boolean };
	let leaving = false;

	/** Tells every page about the new time zone. */
	async function refreshUser() {
		// Asks first: a load that fails would replace this page, and what is typed on it.
		const user = await getCurrentUser().catch(() => null);
		if (user) await invalidateAll();
	}

	let signingOut = $state(false);
	let failed = $state(false);
	const noticeKey = 'viastra-settings-saved';
	const notice = sessionStorage.getItem(noticeKey);
	sessionStorage.removeItem(noticeKey);

	function unsaved() {
		return areas?.dirty() || time?.dirty() || schedule?.dirty() || backup?.busy() || notion?.busy();
	}
	guardUnsaved(() => !leaving && unsaved());

	function reload(locale: string, kind: 'profile' | 'restore') {
		leaving = true;
		sessionStorage.setItem(noticeKey, kind);
		void setLocale(locale === 'en' ? 'en' : 'id', { reload: false });
		window.location.reload();
	}

	async function logout(everywhere: boolean) {
		if (signingOut) return;
		if (everywhere && !confirm(m.settings_signout_confirm())) return;
		signingOut = true;
		failed = false;
		try {
			await leaveAccount({ everywhere });
		} catch {
			failed = true;
		} finally {
			signingOut = false;
		}
	}
</script>

<PageHeader title={m.nav_settings()} />
<div class="settings grid min-w-0 items-start gap-3.5 wrap-anywhere lg:grid-cols-12">
	<div class="grid min-w-0 gap-3.5 lg:col-span-6">
		<Areas bind:this={areas} />
		<section class="card min-w-0">
			<h2 class="mb-3 text-heading">{m.settings_time()}</h2>
			<Loadable resource={profile}>
				{#snippet children(user: User)}
					<TimeLanguage
						{user}
						bind:this={time}
						justSaved={notice === 'profile'}
						canSwitch={() =>
							!(areas?.dirty() || schedule?.dirty() || backup?.busy() || notion?.busy()) ||
							confirm(m.settings_discard())}
						switchTo={(locale: string) => reload(locale, 'profile')}
						onsaved={() => void refreshUser()}
					/>
				{/snippet}
			</Loadable>
		</section>
		<Appearance />
		<Integrations />
	</div>
	<div class="grid min-w-0 gap-3.5 lg:col-span-6">
		<section class="card min-w-0">
			<h2 class="mb-3 text-heading">{m.reminder_title()}</h2>
			<Loadable resource={notifications}>
				{#snippet children(settings: Loaded<typeof notifications>)}
					<Schedule {settings} bind:this={schedule} />
					<PushDevices userId={data.user.id} enabled={settings.webPushEnabled} />
				{/snippet}
			</Loadable>
		</section>
		<Backup
			bind:this={backup}
			restored={notice === 'restore'}
			canRestore={() => !unsaved() || confirm(m.settings_discard())}
			onrestored={async () => {
				if (profile.error) await profile.reload();
				reload(profile.data?.locale ?? data.user.locale, 'restore');
			}}
		/>
		<NotionImport bind:this={notion} />
		<section class="card min-w-0">
			<h2 class="mb-2 text-heading">{m.ai_title()}</h2>
			<p class="mb-3 text-ink-soft">{m.ai_settings_text()}</p>
			<a class="button" href={resolve('/(app)/settings/ai')}>{m.ai_settings_open()}</a>
		</section>
		<section class="card min-w-0">
			<h2 class="mb-3 text-heading">{m.account_heading()}</h2>
			<p class="font-semibold">{data.user.name}</p>
			<p class="text-ink-soft" data-account-email>{data.user.email}</p>
			<div class="mt-4 flex flex-wrap gap-2">
				<button
					class="button"
					type="button"
					aria-disabled={signingOut}
					onclick={() => logout(false)}
				>
					{m.sign_out()}
				</button>
				<button
					class="button button-quiet"
					type="button"
					aria-disabled={signingOut}
					onclick={() => logout(true)}
				>
					{m.sign_out_everywhere()}
				</button>
			</div>
			<p role="alert" class="text-destructive">{failed ? m.sign_out_failed() : ''}</p>
		</section>
	</div>
</div>

<style>
	.settings :global([aria-disabled='true']) {
		opacity: 0.56;
		cursor: not-allowed;
	}
	/* An empty message takes no room in the grid, and is still there to be announced. */
	.settings :global([role='status']:empty),
	.settings :global([role='alert']:empty) {
		position: absolute;
	}
</style>

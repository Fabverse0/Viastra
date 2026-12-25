<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { signOut, type User } from '#lib/api/auth.js';
	import { request } from '#lib/api/client.js';
	import { getNotificationSettings } from '#lib/api/notifications.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import PageTitle from '#lib/components/PageTitle.svelte';
	import Areas from '#lib/components/settings/Areas.svelte';
	import Backup from '#lib/components/settings/Backup.svelte';
	import TimeLanguage from '#lib/components/settings/TimeLanguage.svelte';
	import Schedule from '#lib/components/settings/Schedule.svelte';
	import PushDevices from '#lib/components/settings/PushDevices.svelte';
	import { useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { setLocale } from '#lib/paraglide/runtime.js';
	import { clearPush } from '#lib/push.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const profile = useResource((signal) => request<User>('/me', { signal }));
	const notifications = useResource((signal) => getNotificationSettings({ signal }));
	let time: TimeLanguage;
	let schedule: Schedule;
	let backup: Backup;
	let leaving = false;
	let signingOut = $state(false);
	let failed = $state(false);
	const noticeKey = 'viastra-settings-saved';
	const notice = sessionStorage.getItem(noticeKey);
	sessionStorage.removeItem(noticeKey);

	function unsaved() {
		return time?.dirty() || schedule?.dirty() || backup?.busy();
	}
	guardUnsaved(() => !leaving && unsaved());

	function reload(locale: string, kind: 'profile' | 'restore') {
		leaving = true;
		sessionStorage.setItem(noticeKey, kind);
		void setLocale(locale === 'en' ? 'en' : 'id', { reload: false });
		window.location.reload();
	}

	async function logout(everywhere: boolean) {
		if (signingOut || (unsaved() && !confirm(m.settings_discard()))) return;
		if (everywhere && !confirm(m.settings_signout_confirm())) return;
		signingOut = true;
		failed = false;
		try {
			await signOut({ everywhere });
			leaving = true;
			await clearPush();
			await goto(resolve('/login'), { invalidateAll: true });
		} catch {
			leaving = false;
			failed = true;
		} finally {
			signingOut = false;
		}
	}
</script>

<PageTitle title={m.nav_settings()} />
<div class="settings mt-5 grid min-w-0 items-start gap-3.5 wrap-anywhere lg:grid-cols-2">
	<div class="grid min-w-0 gap-3.5">
		<Areas />
		<section class="card min-w-0">
			<h2>{m.settings_time()}</h2>
			<Loadable resource={profile}>
				{#snippet children(user: User)}
					<div hidden={!!profile.error}>
						<TimeLanguage
							{user}
							bind:this={time}
							justSaved={notice === 'profile'}
							canSwitch={() =>
								!(schedule?.dirty() || backup?.busy()) || confirm(m.settings_discard())}
							switchTo={(locale) => reload(locale, 'profile')}
						/>
					</div>
				{/snippet}
			</Loadable>
		</section>
	</div>
	<div class="grid min-w-0 gap-3.5">
		<section class="card min-w-0">
			<h2>{m.reminder_title()}</h2>
			<Loadable resource={notifications}>
				{#snippet children(settings: Loaded<typeof notifications>)}
					<div hidden={!!notifications.error}>
						<Schedule {settings} bind:this={schedule} />
						<PushDevices userId={data.user.id} enabled={settings.webPushEnabled} />
					</div>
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
		<section class="card min-w-0">
			<h2>{m.account_heading()}</h2>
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
	.settings :global(h2) {
		font-size: 1.1875rem;
		font-weight: 700;
		letter-spacing: -0.02em;
		margin-bottom: 0.875rem;
	}
	.settings :global([aria-disabled='true']) {
		opacity: 0.56;
		cursor: not-allowed;
	}
	.settings :global([role='status']:empty),
	.settings :global([role='alert']:empty) {
		position: absolute;
	}
</style>

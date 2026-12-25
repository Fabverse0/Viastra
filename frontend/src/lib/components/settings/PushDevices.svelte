<script lang="ts">
	import {
		getPushStatus,
		removePushDevice,
		sendTestPush,
		type PushTestResult,
		type PushDevice
	} from '#lib/api/push.js';
	import { patchNotificationSettings } from '#lib/api/notifications.js';
	import { disablePush, enablePush, isPushSupported } from '#lib/push.js';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import { settingsError, deviceName } from '#lib/settings/labels.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	let { userId, enabled }: { userId: string; enabled: boolean } = $props();
	const status = useResource((signal) => getPushStatus({ signal }));
	const action = new Action();
	const supported = isPushSupported();
	let permission = $state(supported ? Notification.permission : undefined);
	let message = $state('');
	let results = $state.raw<PushTestResult[]>([]);
	const testLabels = {
		failed: m.push_failed,
		gone: m.push_gone,
		rejected: m.push_rejected,
		sent: m.push_sent
	};
	const date = new Intl.DateTimeFormat(getLocale(), { dateStyle: 'medium', timeStyle: 'short' });
	function refreshPermission() {
		if (supported) permission = Notification.permission;
	}
	async function change(work: () => Promise<string>) {
		if (action.pending) return;
		results = [];
		message = '';
		await action.run(async () => (message = await work()));
		refreshPermission();
	}
	async function toggle() {
		const saved = await patchNotificationSettings({ webPushEnabled: !enabled });
		return saved.webPushEnabled ? m.push_on() : m.push_off();
	}
	async function register(key: string, stale: boolean) {
		// A push service that gave up on a subscription would refuse the same one again.
		if (stale) await disablePush();
		const answer = await enablePush(userId, key);
		return answer === 'granted'
			? m.push_registered()
			: answer === 'denied'
				? ''
				: m.push_dismissed();
	}
	function remove(device: PushDevice) {
		if (!device.current && !confirm(m.push_remove_confirm({ device: deviceName(device) }))) return;
		void change(async () => {
			if (device.current && supported) await disablePush();
			else await removePushDevice(device.id);
			return m.push_removed();
		});
	}
	async function test() {
		results = (await sendTestPush()).results;
		return results.length ? '' : m.push_empty();
	}
</script>

<svelte:window onfocus={refreshPermission} />
<div class="grid min-w-0 gap-2">
	<h3 class="mt-2 font-bold">{m.push_title()}</h3>
	<Loadable resource={status}>
		{#snippet children({ available, publicKey, devices }: Loaded<typeof status>)}
			{#if !available || !publicKey}
				<p class="text-ink-soft">{m.push_unavailable()}</p>
			{:else}
				<label class="choice">
					<input
						type="checkbox"
						checked={enabled}
						aria-disabled={action.pending}
						onclick={(e) => {
							e.preventDefault();
							void change(toggle);
						}}
					/>
					{m.push_account()}
				</label>
				{#if !supported}
					<p>{m.push_unsupported()}</p>
				{:else if permission === 'denied'}
					<p>{m.push_denied()}</p>
				{:else if !devices.some((d) => d.current && d.status === 'active')}
					{const key = $derived(publicKey)}
					{const stale = $derived(devices.some((d) => d.current))}
					<button
						class="button justify-self-start"
						type="button"
						aria-disabled={action.pending}
						onclick={() => change(() => register(key, stale))}
					>
						{m.push_enable()}
					</button>
				{/if}
				{#if devices.length}
					<ul>
						{#each devices as device (device.id)}
							{const result = $derived(results.find((r) => r.deviceId === device.id))}
							<li class="flex flex-wrap items-center justify-between gap-2 py-2">
								<div>
									<p class="font-semibold wrap-anywhere">{deviceName(device)}</p>
									<p class="text-caption text-ink-soft">
										{device.current
											? m.push_current()
											: m.push_since({ date: date.format(new Date(device.createdAt)) })}
									</p>
									<p role="status">
										{#if result}{testLabels[result.status]()}
										{:else if device.status !== 'active'}{testLabels[device.status]()}
										{/if}
									</p>
								</div>
								<button
									type="button"
									class="button button-quiet"
									aria-disabled={action.pending}
									onclick={() => remove(device)}
								>
									{device.current ? m.push_disable() : m.push_remove()}
								</button>
							</li>
						{/each}
					</ul>
					<button
						class="button justify-self-start"
						type="button"
						aria-disabled={action.pending}
						onclick={() => change(test)}
					>
						{m.push_test()}
					</button>
				{:else}
					<p class="text-caption text-ink-soft">{m.push_empty()}</p>
				{/if}
				<p role="status">{action.pending ? m.saving() : message}</p>
				<p role="alert" class="text-destructive">
					{action.error ? settingsError(action.error) : ''}
				</p>
			{/if}
		{/snippet}
	</Loadable>
</div>

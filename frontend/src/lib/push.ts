import type { ApiOptions } from './api/client';
import { getPushStatus, registerPushDevice, removePushDevice } from './api/push';

const STORAGE_KEY = 'viastra-push';

/** What this browser registered last, and for whom. Another user may sign in here. */
type Registered = { userId: string; endpoint: string };

/** False in an iPhone's browser too, until the app is added to the home screen. */
export function isPushSupported(): boolean {
	return 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
}

/**
 * Turns notifications on for this browser. Call it straight from a click, with what was
 * loaded before, because Safari and Firefox only ask for permission during one. Anything but
 * "granted" means that the user did not agree. It does not change the webPushEnabled setting.
 */
export async function enablePush(
	userId: string,
	publicKey: string,
	options?: ApiOptions
): Promise<NotificationPermission> {
	const permission = await Notification.requestPermission();
	if (permission === 'granted') await subscribe(userId, publicKey, options);
	return permission;
}

/**
 * Brings the server up to date when the browser replaced its subscription, and returns whether
 * notifications are on for this browser. Meant for every start of the app. A device that was
 * removed elsewhere, or whose session ended, stays off until the user turns it on again.
 */
export async function refreshPush(userId: string, options?: ApiOptions): Promise<boolean> {
	const registered = recall();
	if (!isPushSupported() || registered?.userId !== userId) return false;
	const { publicKey, devices } = await getPushStatus(options);
	if (!publicKey) return false;
	const device = devices.find(({ current }) => current);
	if (Notification.permission !== 'granted') {
		if (device) await removePushDevice(device.id, options);
		await forget();
		return false;
	}

	const subscription = await currentSubscription();
	if (subscription?.endpoint !== registered.endpoint || !hasKey(subscription, publicKey)) {
		await subscribe(userId, publicKey, options);
		return true;
	}
	if (!device) {
		await forget();
		return false;
	}
	if (device.status === 'rejected') {
		await subscription.unsubscribe();
		await subscribe(userId, publicKey, options);
	}
	return true;
}

/** Turns notifications off for this browser. */
export async function disablePush(options?: ApiOptions): Promise<void> {
	// First here, so that nothing is shown any more even when the server cannot be reached.
	await forget();
	const { devices } = await getPushStatus(options);
	const device = devices.find(({ current }) => current);
	if (device) await removePushDevice(device.id, options);
}

async function subscribe(userId: string, publicKey: string, options?: ApiOptions) {
	const { pushManager } = await navigator.serviceWorker.ready;
	const old = await pushManager.getSubscription();
	// A browser refuses another key while it has a subscription.
	if (old && !hasKey(old, publicKey)) await old.unsubscribe();
	const subscription = await pushManager.subscribe({
		userVisibleOnly: true,
		applicationServerKey: decode(publicKey)
	});
	const { endpoint, keys } = subscription.toJSON();
	if (!endpoint || !keys?.p256dh || !keys.auth) throw new Error('incomplete push subscription');
	await registerPushDevice({ endpoint, keys: { p256dh: keys.p256dh, auth: keys.auth } }, options);
	const registered: Registered = { userId, endpoint };
	localStorage.setItem(STORAGE_KEY, JSON.stringify(registered));
}

async function currentSubscription() {
	const registration = await navigator.serviceWorker.ready;
	return registration.pushManager.getSubscription();
}

async function forget() {
	const subscription = await currentSubscription();
	await subscription?.unsubscribe();
	localStorage.removeItem(STORAGE_KEY);
}

function recall(): Registered | undefined {
	try {
		return (JSON.parse(localStorage.getItem(STORAGE_KEY) ?? 'null') ?? undefined) as
			Registered | undefined;
	} catch {
		return undefined;
	}
}

function hasKey(subscription: PushSubscription, publicKey: string): boolean {
	const used = subscription.options.applicationServerKey;
	// Not every browser tells which key it used.
	if (!used) return true;
	const wanted = decode(publicKey);
	return (
		used.byteLength === wanted.length &&
		new Uint8Array(used).every((byte, index) => byte === wanted[index])
	);
}

function decode(base64url: string): Uint8Array<ArrayBuffer> {
	const binary = atob(base64url.replaceAll('-', '+').replaceAll('_', '/'));
	return Uint8Array.from(binary, (character) => character.charCodeAt(0));
}

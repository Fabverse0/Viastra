import type { ApiOptions } from './api/client';
import { getPushStatus, registerPushDevice, removePushDevice } from './api/push';

const STORAGE_KEY = 'viastra-push';
const WORKER_LIMIT_MS = 10_000;
const CLEAR_LIMIT_MS = 2_000;

/** What this browser registered last, and for whom. Another user may sign in here. */
type Registered = {
	userId: string;
	endpoint: string;
	/** The server has not confirmed it, so it may still know the endpoint from before. */
	pending?: boolean;
};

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
	if (!isPushSupported() || !registered) return false;
	if (registered.userId !== userId) {
		await forget();
		return false;
	}
	const { publicKey, devices } = await getPushStatus(options);
	if (!publicKey) return false;
	const device = devices.find(({ current }) => current);
	if (!device) {
		await forget();
		return false;
	}
	if (Notification.permission !== 'granted') {
		await removePushDevice(device.id, options);
		await forget();
		return false;
	}

	const subscription = await currentSubscription();
	if (device.status !== 'active') {
		// The push service gave up on this subscription, so the same one would fail again.
		await subscription?.unsubscribe();
		await subscribe(userId, publicKey, options);
	} else if (
		registered.pending ||
		subscription?.endpoint !== registered.endpoint ||
		!hasKey(subscription, publicKey)
	) {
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

/**
 * Leaves nothing of the user who just signed out: no subscription and no notification on the
 * screen. It never fails and never takes long, because signing out must not depend on it.
 */
export async function clearPush(userId?: string): Promise<void> {
	const clear = async () => {
		const registered = recall();
		if (registered && userId !== undefined && registered.userId !== userId) return;
		localStorage.removeItem(STORAGE_KEY);
		const registration = await navigator.serviceWorker.getRegistration();
		await Promise.allSettled([
			registration?.pushManager.getSubscription().then((old) => old?.unsubscribe()),
			registration?.getNotifications().then((shown) => shown.forEach((one) => one.close()))
		]);
	};
	await within(CLEAR_LIMIT_MS, clear()).catch(() => undefined);
}

async function subscribe(userId: string, publicKey: string, options?: ApiOptions) {
	const { pushManager } = await within(WORKER_LIMIT_MS, navigator.serviceWorker.ready);
	const old = await pushManager.getSubscription();
	// The server refuses to hand over the subscription of another user, and a browser refuses
	// another key while it has a subscription.
	if (old && (recall()?.userId !== userId || !hasKey(old, publicKey))) await old.unsubscribe();
	const subscription = await pushManager.subscribe({
		userVisibleOnly: true,
		applicationServerKey: decode(publicKey)
	});
	const { endpoint, keys } = subscription.toJSON();
	if (!endpoint || !keys?.p256dh || !keys.auth) throw new Error('incomplete push subscription');
	// Before the request, because its answer can get lost.
	remember({ userId, endpoint, pending: true });
	await registerPushDevice({ endpoint, keys: { p256dh: keys.p256dh, auth: keys.auth } }, options);
	remember({ userId, endpoint });
}

/** A service worker that cannot be installed keeps `ready` waiting forever. */
async function within<T>(limitMs: number, work: Promise<T>): Promise<T> {
	let timer: ReturnType<typeof setTimeout> | undefined;
	const limit = new Promise<never>((_, reject) => {
		timer = setTimeout(
			() => reject(new Error(`the service worker did not answer within ${limitMs} ms`)),
			limitMs
		);
	});
	try {
		return await Promise.race([work, limit]);
	} finally {
		clearTimeout(timer);
	}
}

async function currentSubscription() {
	const registration = await navigator.serviceWorker.getRegistration();
	return (await registration?.pushManager.getSubscription()) ?? null;
}

function remember(registered: Registered) {
	localStorage.setItem(STORAGE_KEY, JSON.stringify(registered));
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

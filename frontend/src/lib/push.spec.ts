import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { PushDevice } from './api/push';
import { clearPush, disablePush, enablePush, isPushSupported, refreshPush } from './push';

const KEY = 'BAEC_-8';
const OTHER_KEY = 'BAECAwQ';
const bytes = (key: string) => Uint8Array.from(Buffer.from(key, 'base64url')).buffer;

/** A browser whose push service hands out a new endpoint for every new subscription. */
class FakeBrowser {
	permission: NotificationPermission = 'granted';
	subscription: FakeSubscription | null = null;
	created = 0;
	shown = [{ close: vi.fn() }, { close: vi.fn() }];
	storage = new Map<string, string>();

	readonly pushManager = {
		getSubscription: () => Promise.resolve(this.subscription),
		subscribe: (options: { userVisibleOnly: boolean; applicationServerKey: Uint8Array }) => {
			if (!options.userVisibleOnly) throw new Error('refused');
			this.subscription ??= new FakeSubscription(
				this,
				`https://push.example/${++this.created}`,
				new Uint8Array(options.applicationServerKey).buffer
			);
			return Promise.resolve(this.subscription);
		}
	};
}

class FakeSubscription {
	readonly options: { applicationServerKey: ArrayBuffer };

	constructor(
		readonly browser: FakeBrowser,
		readonly endpoint: string,
		applicationServerKey: ArrayBuffer
	) {
		this.options = { applicationServerKey };
	}

	unsubscribe() {
		this.browser.subscription = null;
		return Promise.resolve(true);
	}

	toJSON() {
		return {
			endpoint: this.endpoint,
			expirationTime: null,
			keys: { p256dh: 'point', auth: 'secret' }
		};
	}
}

const device = (values: Partial<PushDevice> = {}): PushDevice => ({
	id: 'device',
	browser: 'chrome',
	platform: 'windows',
	current: true,
	status: 'active',
	createdAt: '2027-01-05T00:00:00Z',
	...values
});

let browser: FakeBrowser;
let devices: PushDevice[];
let publicKey: string | null;
const fetchFn = vi.fn<typeof fetch>();
const options = { fetchFn };

/** The requests that change something, as "path body". */
const changes = () =>
	fetchFn.mock.calls
		.filter(([, init]) => init?.method === 'POST')
		.map(([url, init]) => `${url as string} ${(init?.body as string | undefined) ?? ''}`.trim());
const registering = (endpoint: string) =>
	`/api/push/devices ${JSON.stringify({ endpoint, keys: { p256dh: 'point', auth: 'secret' } })}`;

const stubWorker = (ready: Promise<unknown>, registration: Promise<unknown>) =>
	vi.stubGlobal('navigator', {
		serviceWorker: { ready, getRegistration: () => registration }
	});
const never = new Promise<never>(() => {});

beforeEach(() => {
	browser = new FakeBrowser();
	devices = [device()];
	publicKey = KEY;
	fetchFn.mockReset().mockImplementation((url, init) => {
		if (init?.method === 'GET') {
			return Promise.resolve(Response.json({ available: true, publicKey, devices }));
		}
		if ((url as string).endsWith('/remove')) {
			return Promise.resolve(new Response(null, { status: 204 }));
		}
		return Promise.resolve(Response.json(device(), { status: 201 }));
	});
	const registration = {
		pushManager: browser.pushManager,
		getNotifications: () => Promise.resolve(browser.shown)
	};
	stubWorker(Promise.resolve(registration), Promise.resolve(registration));
	vi.stubGlobal('Notification', {
		requestPermission: () => Promise.resolve(browser.permission),
		get permission() {
			return browser.permission;
		}
	});
	vi.stubGlobal('window', { PushManager: {}, Notification: {} });
	vi.stubGlobal('localStorage', {
		getItem: (key: string) => browser.storage.get(key) ?? null,
		setItem: (key: string, value: string) => browser.storage.set(key, value),
		removeItem: (key: string) => browser.storage.delete(key)
	});
});

afterEach(() => {
	vi.unstubAllGlobals();
	vi.useRealTimers();
});

it('knows when the browser cannot do it', () => {
	expect(isPushSupported()).toBe(true);
	vi.stubGlobal('window', { Notification: {} });
	expect(isPushSupported()).toBe(false);
});

it('subscribes with the key of the server and registers', async () => {
	await expect(enablePush('me', KEY, options)).resolves.toBe('granted');
	expect(browser.subscription?.options.applicationServerKey).toEqual(bytes(KEY));
	expect(changes()).toEqual([registering('https://push.example/1')]);
});

it.each(['denied', 'default'] as const)('does nothing when permission is %s', async (answer) => {
	browser.permission = answer;
	await expect(enablePush('me', KEY, options)).resolves.toBe(answer);
	expect(browser.subscription).toBeNull();
	expect(fetchFn).not.toHaveBeenCalled();
});

it('leaves an unchanged subscription alone', async () => {
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	await expect(refreshPush('me', options)).resolves.toBe(true);
	expect(changes()).toEqual([]);
});

it.each([
	['the browser dropped it', () => (browser.subscription = null)],
	[
		'the browser replaced it',
		() =>
			(browser.subscription = new FakeSubscription(browser, 'https://push.example/2', bytes(KEY)))
	],
	['the server has another key', () => (publicKey = OTHER_KEY)],
	['the push service refused it', () => (devices = [device({ status: 'rejected' })])],
	['the push service lost it', () => (devices = [device({ status: 'gone' })])]
])('registers again when %s', async (_, change) => {
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	change();
	await expect(refreshPush('me', options)).resolves.toBe(true);
	expect(changes()).toEqual([registering('https://push.example/2')]);
	expect(browser.subscription?.options.applicationServerKey).toEqual(bytes(publicKey ?? ''));
});

it.each([
	['kept its subscription', () => {}],
	['dropped its subscription', () => (browser.subscription = null)],
	['has a key the server no longer uses', () => (publicKey = OTHER_KEY)]
])('stays off after its device was removed elsewhere, when the browser %s', async (_, change) => {
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	devices = [device({ current: false })];
	change();
	await expect(refreshPush('me', options)).resolves.toBe(false);
	expect(changes()).toEqual([]);
	expect(browser.subscription).toBeNull();
	expect(browser.storage.size).toBe(0);
});

it('never registers a browser for a user who did not ask for it', async () => {
	await expect(refreshPush('me', options)).resolves.toBe(false);
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	await expect(refreshPush('someone else', options)).resolves.toBe(false);
	expect(fetchFn).not.toHaveBeenCalled();
	expect(browser.subscription).toBeNull();
	expect(browser.storage.size).toBe(0);
});

it('takes a new subscription when another user turns notifications on', async () => {
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	await enablePush('someone else', KEY, options);
	expect(changes()).toEqual([registering('https://push.example/2')]);
});

it.each([
	['the server has the device', () => {}, true, ['https://push.example/1']],
	['the server has no device', () => (devices = []), false, []]
])('sets things right after a lost answer when %s', async (_, change, on, endpoints) => {
	const answer = fetchFn.getMockImplementation()!;
	fetchFn.mockRejectedValueOnce(new TypeError('connection lost'));
	await expect(enablePush('me', KEY, options)).rejects.toThrow();
	fetchFn.mockReset().mockImplementation(answer);
	change();
	await expect(refreshPush('me', options)).resolves.toBe(on);
	expect(changes()).toEqual(endpoints.map(registering));
	expect(browser.subscription !== null).toBe(on);

	fetchFn.mockClear();
	await expect(refreshPush('me', options)).resolves.toBe(on);
	expect(changes()).toEqual([]);
});

it('says so when the service worker never starts', async () => {
	vi.useFakeTimers();
	stubWorker(never, Promise.resolve(undefined));
	const enabling = expect(enablePush('me', KEY, options)).rejects.toThrow('service worker');
	await vi.advanceTimersByTimeAsync(10_000);
	await enabling;
	expect(fetchFn).not.toHaveBeenCalled();
});

it('can be turned off without a service worker', async () => {
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	stubWorker(never, Promise.resolve(undefined));
	await disablePush(options);
	expect(changes()).toEqual(['/api/push/devices/device/remove']);
	expect(browser.storage.size).toBe(0);
});

it('leaves nothing behind after signing out', async () => {
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	await clearPush();
	expect(browser.subscription).toBeNull();
	expect(browser.storage.size).toBe(0);
	for (const { close } of browser.shown) expect(close).toHaveBeenCalledOnce();
	expect(fetchFn).not.toHaveBeenCalled();
});

it('closes the notifications even when the browser keeps its subscription', async () => {
	await enablePush('me', KEY, options);
	browser.subscription!.unsubscribe = () => Promise.reject(new Error('refused'));
	await clearPush();
	for (const { close } of browser.shown) expect(close).toHaveBeenCalledOnce();
});

it.each([
	['has no service worker', () => vi.stubGlobal('navigator', {})],
	['has none registered', () => stubWorker(never, Promise.resolve(undefined))],
	['fails', () => stubWorker(never, Promise.reject(new Error('broken')))],
	['hangs', () => stubWorker(never, never)]
])('never holds up signing out when the browser %s', async (_, breakIt) => {
	vi.useFakeTimers();
	breakIt();
	const cleared = expect(clearPush()).resolves.toBeUndefined();
	await vi.advanceTimersByTimeAsync(2_000);
	await cleared;
});

it('removes the device when the user took back the permission', async () => {
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	browser.permission = 'denied';
	await expect(refreshPush('me', options)).resolves.toBe(false);
	expect(changes()).toEqual(['/api/push/devices/device/remove']);
});

it('unsubscribes even when the server cannot be reached', async () => {
	await enablePush('me', KEY, options);
	fetchFn.mockReset().mockRejectedValue(new TypeError('offline'));
	await expect(disablePush(options)).rejects.toThrow();
	expect(browser.subscription).toBeNull();
});

it('unsubscribes and removes only its own device', async () => {
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	devices = [device({ id: 'phone', current: false }), device()];
	await disablePush(options);
	expect(browser.subscription).toBeNull();
	expect(changes()).toEqual(['/api/push/devices/device/remove']);
	await expect(refreshPush('me', options)).resolves.toBe(false);
});

import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { PushDevice } from './api/push';
import { disablePush, enablePush, isPushSupported, refreshPush } from './push';

const KEY = 'BAEC_-8';
const OTHER_KEY = 'BAECAwQ';
const bytes = (key: string) => Uint8Array.from(Buffer.from(key, 'base64url')).buffer;

/** A browser whose push service hands out a new endpoint for every new subscription. */
class FakeBrowser {
	permission: NotificationPermission = 'granted';
	subscription: FakeSubscription | null = null;
	created = 0;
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
	vi.stubGlobal('navigator', {
		serviceWorker: { ready: Promise.resolve({ pushManager: browser.pushManager }) }
	});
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

afterEach(() => vi.unstubAllGlobals());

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
	['the push service refused it', () => (devices = [device({ status: 'rejected' })])]
])('registers again when %s', async (_, change) => {
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	change();
	await expect(refreshPush('me', options)).resolves.toBe(true);
	expect(changes()).toEqual([registering('https://push.example/2')]);
	expect(browser.subscription?.options.applicationServerKey).toEqual(bytes(publicKey ?? ''));
});

it('stays off after the device was removed elsewhere or its session ended', async () => {
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	devices = [device({ current: false })];
	await expect(refreshPush('me', options)).resolves.toBe(false);
	expect(changes()).toEqual([]);
	expect(browser.subscription).toBeNull();
	await expect(refreshPush('me', options)).resolves.toBe(false);
});

it('never registers a browser for a user who did not ask for it', async () => {
	await expect(refreshPush('me', options)).resolves.toBe(false);
	await enablePush('me', KEY, options);
	fetchFn.mockClear();
	browser.subscription = null;
	await expect(refreshPush('someone else', options)).resolves.toBe(false);
	expect(fetchFn).not.toHaveBeenCalled();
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

import { pathSegment, request, type ApiOptions } from './client';

/** The server calls up to ten devices and gives up on them after 12 seconds. */
const TEST_TIMEOUT_MS = 20_000;

export type PushDevice = {
	id: string;
	browser: 'chrome' | 'edge' | 'firefox' | 'opera' | 'safari' | 'samsung' | 'other';
	platform: 'android' | 'chromeos' | 'ios' | 'linux' | 'macos' | 'windows' | 'other';
	/** True for the device that this session registered. */
	current: boolean;
	/** A rejected device is tried again after a day. A gone one has to register again. */
	status: 'active' | 'rejected' | 'gone';
	createdAt: string;
};

export type PushStatus = {
	/** False when the server has no key. Then publicKey is null. */
	available: boolean;
	publicKey: string | null;
	devices: PushDevice[];
};

export type RegisterPushDeviceInput = {
	endpoint: string;
	keys: { p256dh: string; auth: string };
};

export type PushTestResult = {
	deviceId: string;
	/** Failed may pass. Gone means that the browser gave up its subscription. */
	status: 'sent' | 'gone' | 'rejected' | 'failed';
};

export function getPushStatus(options?: ApiOptions) {
	return request<PushStatus>('/push', options);
}

export function registerPushDevice(body: RegisterPushDeviceInput, options?: ApiOptions) {
	return request<PushDevice>('/push/devices', { ...options, method: 'POST', body });
}

export function removePushDevice(id: string, options?: ApiOptions) {
	return request<void>(`/push/devices/${pathSegment(id)}/remove`, { ...options, method: 'POST' });
}

/** Answers 429 `too_many_tests` while a test is running and for 10 seconds after it. */
export function sendTestPush(options?: ApiOptions) {
	return request<{ results: PushTestResult[] }>('/push/test', {
		...options,
		method: 'POST',
		timeoutMs: TEST_TIMEOUT_MS
	});
}

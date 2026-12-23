// Pure rules for notifications, kept apart so they can be tested without a service worker.
import { isApiPath } from './rules.js';

export type PushNotification = {
	title: string;
	body: string;
	tag: string | undefined;
	lang: string | undefined;
	path: string;
};

/** What the worker asks an open window to do. */
export type OpenPathMessage = { type: 'open-path'; path: string };

/**
 * Reads what the server sent, see backend/internal/notifications/message.go. The result can
 * always be shown, because browsers take the permission away when a push shows nothing.
 */
export function readPush(text: string | undefined, origin: string): PushNotification {
	let data: Record<string, unknown> = {};
	try {
		data = Object(JSON.parse(text ?? '')) as Record<string, unknown>;
	} catch {
		// Shown with the name of the app only.
	}
	const string = (value: unknown) => (typeof value === 'string' && value ? value : undefined);
	return {
		title: string(data.title) ?? 'Viastra',
		body: string(data.body) ?? '',
		tag: string(data.tag),
		lang: string(data.lang),
		path: safePath(data.url, origin)
	};
}

/** Returns a page of this app. Anything else, another site included, becomes the start page. */
export function safePath(target: unknown, origin: string): string {
	if (typeof target !== 'string') return '/';
	try {
		const url = new URL(target, origin);
		// Two slashes at the start would name another site once the origin is gone.
		if (url.origin !== origin || url.pathname.startsWith('//')) return '/';
		if (isApiPath(decodeURIComponent(url.pathname))) return '/';
		return url.pathname + url.search + url.hash;
	} catch {
		return '/';
	}
}

export function isOpenPathMessage(data: unknown): data is OpenPathMessage {
	const message = Object(data) as Partial<Record<keyof OpenPathMessage, unknown>>;
	return message.type === 'open-path' && typeof message.path === 'string';
}

/** The part of the worker's `clients` used here. The app compiles this file without worker types. */
type Windows = {
	matchAll(options: { type: 'window'; includeUncontrolled: boolean }): Promise<
		ReadonlyArray<{
			focused: boolean;
			focus(): Promise<unknown>;
			postMessage(message: unknown): void;
		}>
	>;
	openWindow(url: string): Promise<unknown>;
};

/** Shows a page in the open window that was used last, or in a new one. */
export async function openPath(clients: Windows, path: string): Promise<void> {
	// A window that was opened or reloaded without this worker is not controlled by it.
	const windows = await clients.matchAll({ type: 'window', includeUncontrolled: true });
	const open = windows.find((client) => client.focused) ?? windows[0];
	if (!open) {
		await clients.openWindow(path);
		return;
	}
	await open.focus();
	// The page goes there by itself, so that the app does not have to load again.
	const message: OpenPathMessage = { type: 'open-path', path };
	open.postMessage(message);
}

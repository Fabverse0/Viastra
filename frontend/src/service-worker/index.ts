import { version } from '$app/env';
import { assets, immutable } from '$app/manifest';
import { self } from '$app/service-worker';
import { readPush, safePath, type OpenPathMessage } from './notifications.js';
import { fetchForCache, isApiPath, shellMatchesBuild } from './rules.js';

const CACHE_PREFIX = 'viastra-';
const CACHE = `${CACHE_PREFIX}${version}`;

// Manifest paths are relative to the folder this worker is served from.
const toPathname = (path: string) => new URL(path, self.location.href).pathname;

// Every route is the same empty SPA document, so one cached copy serves them all.
const SHELL = toPathname('./');
// Personal data lives under /api, so nothing there may enter the cache.
const cacheable = (files: ReadonlyArray<{ path: string }>) =>
	files.map((file) => toPathname(file.path)).filter((path) => !isApiPath(path));
const BUILD_FILES = cacheable(immutable);
const STATIC_FILES = cacheable(assets);
const PRECACHED = new Set<string>([...BUILD_FILES, ...STATIC_FILES]);

async function precache() {
	// Checked before anything is written. A refused install is tried again on a later visit.
	const shell = await fetchForCache(SHELL, { cache: 'reload' });
	if (!shellMatchesBuild(await shell.clone().text(), SHELL, new Set(BUILD_FILES))) {
		throw new Error('the app shell belongs to another release');
	}

	const cache = await caches.open(CACHE);
	const store = async (path: string, init: RequestInit) =>
		cache.put(path, await fetchForCache(path, init));
	try {
		// Build files have a hash in their name. The others do not, so skip the HTTP cache for them.
		await Promise.all([
			...BUILD_FILES.map((path) => store(path, {})),
			...STATIC_FILES.map((path) => store(path, { cache: 'reload' })),
			cache.put(SHELL, shell)
		]);
	} catch (error) {
		await caches.delete(CACHE);
		throw error;
	}
}

async function deleteOldCaches() {
	for (const key of await caches.keys()) {
		if (key.startsWith(CACHE_PREFIX) && key !== CACHE) await caches.delete(key);
	}
}

async function fromCache(path: string, request: Request) {
	const cache = await caches.open(CACHE);
	return (await cache.match(path, { ignoreVary: true })) ?? fetch(request);
}

self.addEventListener('install', (event) => {
	event.waitUntil(precache());
});

self.addEventListener('activate', (event) => {
	event.waitUntil(deleteOldCaches());
});

self.addEventListener('fetch', (event) => {
	const { request } = event;
	const url = new URL(request.url);
	if (request.method !== 'GET' || url.origin !== self.location.origin) return;

	// Personal data and sign-in must always be live, so /api is never cached or answered here.
	if (isApiPath(url.pathname)) return;

	if (PRECACHED.has(url.pathname)) {
		event.respondWith(fromCache(url.pathname, request));
	} else if (request.mode === 'navigate') {
		event.respondWith(fetch(request).catch(() => fromCache(SHELL, request)));
	}
});

self.addEventListener('push', (event) => {
	const { title, path, ...options } = readPush(event.data?.text(), self.location.origin);
	event.waitUntil(
		self.registration.showNotification(title, {
			...options,
			icon: toPathname('icon-192.png'),
			data: path
		})
	);
});

async function openPath(path: string) {
	const windows = await self.clients.matchAll({ type: 'window' });
	const open = windows.find((client) => client.focused) ?? windows[0];
	if (!open) {
		await self.clients.openWindow(path);
		return;
	}
	await open.focus();
	// The page goes there by itself, because loading it again would lose unsaved text.
	const message: OpenPathMessage = { type: 'open-path', path };
	open.postMessage(message);
}

self.addEventListener('notificationclick', (event) => {
	event.notification.close();
	event.waitUntil(openPath(safePath(event.notification.data, self.location.origin)));
});

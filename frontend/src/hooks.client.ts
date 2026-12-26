import { mount } from 'svelte';
import { goto } from '$app/navigation';
import { useServerWake } from '#lib/api/client.js';
import { serverWake } from '#lib/api/server-wake.svelte.js';
import ServerWaking from '#lib/components/shell/ServerWaking.svelte';
import { getLocale } from '#lib/paraglide/runtime.js';
import { watchTheme } from '#lib/ui/theme.js';
import { isOpenPathMessage } from './service-worker/notifications.js';

// Changing the language reloads the page, so setting this once per load is enough.
document.documentElement.lang = getLocale();

// Mounted beside the app, because nothing of the app is on screen while its first data loads.
useServerWake(serverWake);
mount(ServerWaking, { target: document.body, props: { wake: serverWake } });

// app.html already set the theme for the first paint.
watchTheme();

// Someone clicked a notification while this window was open.
navigator.serviceWorker?.addEventListener('message', ({ data }) => {
	// The worker already made it a full path.
	// eslint-disable-next-line svelte/no-navigation-without-resolve
	if (isOpenPathMessage(data)) void goto(data.path);
});

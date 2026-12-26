import { goto } from '$app/navigation';
import { getLocale } from '#lib/paraglide/runtime.js';
import { watchTheme } from '#lib/ui/theme.js';
import { isOpenPathMessage } from './service-worker/notifications.js';

// Changing the language reloads the page, so setting this once per load is enough.
document.documentElement.lang = getLocale();

// app.html already set the theme for the first paint.
watchTheme();

// Someone clicked a notification while this window was open.
navigator.serviceWorker?.addEventListener('message', ({ data }) => {
	// The worker already made it a full path.
	// eslint-disable-next-line svelte/no-navigation-without-resolve
	if (isOpenPathMessage(data)) void goto(data.path);
});

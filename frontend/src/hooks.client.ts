import { getLocale } from '#lib/paraglide/runtime.js';

// Changing the language reloads the page, so setting this once per load is enough.
document.documentElement.lang = getLocale();

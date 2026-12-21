<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale, setLocale } from '#lib/paraglide/runtime.js';

	const otherLocale = getLocale() === 'id' ? 'en' : 'id';
</script>

<!-- The label is written in the language it switches to. -->
<button type="button" class="button" lang={otherLocale} onclick={() => setLocale(otherLocale)}>
	{m.switch_language()}
</button>

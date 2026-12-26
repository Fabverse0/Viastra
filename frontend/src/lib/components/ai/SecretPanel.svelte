<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import ConnectGuide from './ConnectGuide.svelte';
	import CopyText from './CopyText.svelte';

	let { secret, oncopied, close }: { secret: string; oncopied: () => void; close: () => void } =
		$props();
</script>

<p class="mb-4">{m.ai_secret_warning()}</p>
<p class="mb-1 text-sm font-semibold">{m.ai_secret_label()}</p>
<CopyText text={secret} copyLabel={m.ai_secret_copy()} main {oncopied} />
<section class="mt-6 border-t border-hairline pt-5">
	<h3 class="mb-3 text-heading">{m.ai_connect()}</h3>
	<ConnectGuide />
</section>
<button type="button" class="button mt-6 w-full" onclick={close}>{m.ai_secret_done()}</button>

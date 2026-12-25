<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { signOut } from '#lib/api/auth.js';
	import { m } from '#lib/paraglide/messages.js';
	import { clearPush } from '#lib/push.js';

	let { everywhere = false }: { everywhere?: boolean } = $props();

	let pending = $state(false);
	let failed = $state(false);

	async function handleClick() {
		pending = true;
		failed = false;
		try {
			await signOut({ everywhere });
			await clearPush();
			await goto(resolve('/login'), { invalidateAll: true });
		} catch {
			failed = true;
		} finally {
			pending = false;
		}
	}
</script>

<div>
	<button type="button" class="button" disabled={pending} onclick={handleClick}>
		{#if pending}
			{m.sign_out_pending()}
		{:else if everywhere}
			{m.sign_out_everywhere()}
		{:else}
			{m.sign_out()}
		{/if}
	</button>
	<div role="alert">
		{#if failed}<p class="mt-2 text-late">{m.sign_out_failed()}</p>{/if}
	</div>
</div>

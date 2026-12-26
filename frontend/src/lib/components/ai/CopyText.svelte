<script lang="ts">
	import { copyText } from '#lib/achievements/post.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		text,
		copyLabel,
		main = false,
		oncopied
	}: {
		text: string;
		copyLabel: string;
		/** The one thing to do here. Starts with the focus. */
		main?: boolean;
		oncopied?: () => void;
	} = $props();

	let shown: HTMLElement;
	let result = $state<'copied' | 'by_hand'>();

	/** Not a text field, because a browser may store what is in a field to restore the page. */
	const field = {
		focus: () => shown.focus(),
		select: () => getSelection()?.selectAllChildren(shown)
	};

	async function copy() {
		result = undefined;
		result = (await copyText(text, field)) ? 'copied' : 'by_hand';
		if (result === 'copied') oncopied?.();
	}
</script>

<!-- A browser that translates the page would send the text away, and change it. -->
<code
	bind:this={shown}
	tabindex="-1"
	translate="no"
	class="block rounded-block bg-wash p-3.5 font-sans font-medium wrap-anywhere whitespace-pre-wrap select-all"
	oncopy={() => oncopied?.()}
>
	{text}
</code>
<div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1">
	<button
		type="button"
		class={main ? 'button-solid' : 'button'}
		{@attach (button: HTMLButtonElement) => {
			if (main) button.focus();
		}}
		onclick={copy}
	>
		{copyLabel}
	</button>
	<p role="status" class="text-caption text-ink-soft">
		{result === 'copied' ? m.ai_copied() : result === 'by_hand' ? m.ai_copy_by_hand() : ''}
	</p>
</div>

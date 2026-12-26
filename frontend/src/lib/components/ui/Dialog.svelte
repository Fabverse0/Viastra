<script lang="ts">
	import type { Snippet } from 'svelte';
	import XIcon from 'phosphor-svelte/lib/XIcon';
	import { m } from '#lib/paraglide/messages.js';

	let {
		open = $bindable(false),
		title,
		kind = 'dialog',
		onclose,
		children
	}: {
		open?: boolean;
		title: string;
		/** A panel brings its own top row, sits high on a laptop, and fills a phone. */
		kind?: 'dialog' | 'panel';
		onclose?: () => void;
		/** Only exists while the dialog is open. */
		children: Snippet<[close: () => void]>;
	} = $props();

	const id = $props.id();
	let dialog: HTMLDialogElement;
	let usedKeyboard = false;
	let pressedOutside = false;

	const close = () => dialog.close();

	$effect(() => {
		if (!open) {
			dialog.close();
			return;
		}
		// What someone does with the keyboard should not wait for an animation.
		dialog.style.transition = usedKeyboard ? 'none' : '';
		dialog.showModal();
		// The browser would choose the first control, which is the close button.
		const start = dialog.querySelector<HTMLElement>('[data-autofocus]');
		(start?.matches('input, textarea, select, button, a')
			? start
			: start?.querySelector<HTMLElement>('.field')
		)?.focus();
	});

	function closed() {
		// The event comes later than the closing, so the dialog may be open again by now.
		if (dialog.open) return;
		open = false;
		onclose?.();
	}
</script>

<svelte:window
	onkeydowncapture={() => (usedKeyboard = true)}
	onpointerdowncapture={() => (usedKeyboard = false)}
/>

<!-- Escape and the back gesture close it without help. The click is only for the area around it. -->
<dialog
	bind:this={dialog}
	class={kind}
	aria-labelledby="{id}-title"
	onclose={closed}
	onpointerdown={(event) => (pressedOutside = event.target === dialog)}
	onclick={(event) => {
		if (pressedOutside && event.target === dialog) close();
	}}
>
	{#if open}
		<div class="content">
			{#if kind === 'dialog'}
				<div class="top">
					<h2 id="{id}-title" class="min-w-0 flex-1 text-group wrap-anywhere">{title}</h2>
					<button type="button" class="icon-button plain" aria-label={m.ui_close()} onclick={close}>
						<XIcon weight="bold" size="1.25rem" aria-hidden="true" />
					</button>
				</div>
			{:else}
				<h2 id="{id}-title" class="sr-only">{title}</h2>
			{/if}
			{@render children(close)}
		</div>
	{/if}
</dialog>

<style>
	dialog {
		position: fixed;
		width: 100%;
		max-width: none;
		padding: 0;
		border: 0;
		background: var(--color-sheet);
		color: var(--color-ink);
		overflow: hidden;
		transition:
			transform 280ms var(--ease-sheet),
			opacity 200ms;
	}
	dialog::backdrop {
		background: var(--color-scrim);
		/* Keeps the page behind it still. */
		overflow: hidden;
		overscroll-behavior: contain;
	}
	.content {
		max-height: inherit;
		overflow-y: auto;
		overscroll-behavior: contain;
	}
	.dialog {
		inset: auto 0 0;
		margin: 0;
		max-height: 90dvh;
		border-radius: var(--radius-dialog) var(--radius-dialog) 0 0;
	}
	.dialog .content {
		padding: 1rem 1.125rem calc(1.25rem + env(safe-area-inset-bottom));
	}
	.panel {
		inset: 0;
		margin: 0;
		height: 100dvh;
		max-height: none;
	}
	.panel .content {
		display: flex;
		flex-direction: column;
		height: 100%;
		padding-top: env(safe-area-inset-top);
		overflow: hidden;
	}
	.top {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		margin-bottom: 0.75rem;
	}
	.plain {
		background: var(--color-wash);
		box-shadow: none;
	}
	@starting-style {
		.dialog[open] {
			transform: translateY(100%);
		}
		.panel[open] {
			opacity: 0;
			transform: translateY(24px);
		}
	}
	@media (width >= 48rem) {
		dialog {
			border-radius: var(--radius-dialog);
			box-shadow: 0 40px 80px -30px #000000a0;
			transition:
				transform 200ms var(--ease-enter),
				opacity 200ms;
		}
		.dialog {
			inset: 0;
			margin: auto;
			width: min(30rem, calc(100% - 3rem));
			height: fit-content;
			max-height: calc(100dvh - 4rem);
			border-radius: var(--radius-dialog);
		}
		.dialog .content {
			padding: 1.375rem 1.5rem 1.5rem;
		}
		.panel {
			inset: 5.75rem 0 auto;
			margin-inline: auto;
			width: min(38.75rem, calc(100% - 3rem));
			height: fit-content;
			max-height: calc(100dvh - 8rem);
		}
		.panel .content {
			height: auto;
		}
		@starting-style {
			.dialog[open],
			.panel[open] {
				opacity: 0;
				transform: scale(0.97);
			}
		}
	}
</style>

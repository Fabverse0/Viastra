<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { isTextField } from '#lib/ui/text-field.js';
	import { toast } from '#lib/ui/toast.svelte.js';

	let before: EventTarget | null = null;

	function handleKey(event: KeyboardEvent) {
		const undoes =
			event.key.toLowerCase() === 'z' &&
			(event.ctrlKey || event.metaKey) &&
			!event.shiftKey &&
			!event.altKey;
		if (!undoes || !toast.current?.undo || isTextField(document.activeElement)) return;
		event.preventDefault();
		void undo();
	}

	async function undo() {
		const target = before;
		await toast.undo();
		// The button is gone now, so keyboard users continue where they came from.
		if (document.activeElement === document.body && target instanceof HTMLElement) target.focus();
	}
</script>

<svelte:window onkeydown={handleKey} />

<!-- Always there, because a screen reader only announces changes inside an existing region. -->
<div
	class={['toast on-panel', toast.current && 'shown']}
	role="presentation"
	onpointerenter={toast.pause}
	onpointerleave={toast.resume}
	onfocusin={(event) => {
		before = event.relatedTarget;
		toast.pause();
	}}
	onfocusout={toast.resume}
>
	<p role="status">{toast.current?.text ?? ''}</p>
	{#if toast.current?.undo}
		<button type="button" onclick={undo}>{m.ui_undo()}</button>
	{/if}
</div>

<style>
	.toast {
		--color-focus-ring: #9db9d8;
		position: fixed;
		z-index: 40;
		bottom: calc(6.25rem + env(safe-area-inset-bottom));
		left: 50%;
		display: flex;
		align-items: center;
		gap: 0.875rem;
		width: max-content;
		max-width: min(35rem, calc(100% - 1.75rem));
		min-height: 3.625rem;
		padding: 0.4375rem 0.4375rem 0.4375rem 1.25rem;
		border-radius: 1.8125rem;
		background: var(--color-panel);
		color: var(--color-on-ink);
		box-shadow:
			0 0 0 1px #ffffff38,
			0 22px 40px -16px #0000008c;
		opacity: 0;
		transform: translate(-50%, 1rem);
		pointer-events: none;
	}
	.shown {
		opacity: 1;
		transform: translate(-50%, 0);
		pointer-events: auto;
		transition:
			transform 220ms var(--ease-enter),
			opacity 220ms;
	}
	p {
		min-width: 0;
		padding-right: 0.8125rem;
		font-size: 0.9375rem;
		font-weight: 550;
		line-height: 1.35;
		overflow-wrap: anywhere;
	}
	p:has(+ button) {
		padding-right: 0;
	}
	button {
		flex: none;
		min-height: 2.75rem;
		padding-inline: 1.0625rem;
		border-radius: 1.375rem;
		background: #fcfcfb;
		color: var(--color-ink);
		font-size: 0.9375rem;
		font-weight: 700;
	}
	button:active {
		background: #d6d6d2;
	}
	@media (hover: hover) and (pointer: fine) {
		button:hover {
			background: #e4e4e0;
		}
	}
	@media (width >= 48rem) {
		.toast {
			bottom: 1.75rem;
		}
	}
</style>

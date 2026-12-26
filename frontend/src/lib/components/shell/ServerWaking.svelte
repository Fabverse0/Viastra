<script lang="ts">
	import MoonIcon from 'phosphor-svelte/lib/MoonIcon';
	import type { ServerWake } from '#lib/api/server-wake.svelte.js';
	import { m } from '#lib/paraglide/messages.js';

	let { wake }: { wake: ServerWake } = $props();

	// In the top layer, so that it also lies above an open dialog with a write that waits.
	const openOnTop = (node: HTMLElement) => node.showPopover();
</script>

<!-- Always there, because a screen reader only announces changes inside an existing region. -->
<p class="sr-only" role="status">
	{wake.waking ? `${m.server_waking()} ${m.server_waking_detail()}` : ''}
</p>
{#if wake.waking}
	<div class="waking on-panel" popover="manual" aria-hidden="true" {@attach openOnTop}>
		<MoonIcon weight="bold" size="1.375rem" class="shrink-0" />
		<div class="min-w-0">
			<p class="font-semibold">{m.server_waking()}</p>
			<p class="text-on-ink-soft">{m.server_waking_detail()}</p>
		</div>
	</div>
{/if}

<style>
	.waking {
		position: fixed;
		inset: auto 0 calc(6.25rem + env(safe-area-inset-bottom));
		display: flex;
		align-items: flex-start;
		gap: 0.75rem;
		width: max-content;
		max-width: min(28rem, calc(100% - 1.75rem));
		margin-inline: auto;
		padding: 0.875rem 1.25rem;
		border: 0;
		border-radius: 1.5rem;
		background: var(--color-panel);
		color: var(--color-on-ink);
		box-shadow:
			0 0 0 1px #ffffff38,
			0 22px 40px -16px #0000008c;
		font-size: 0.9375rem;
		line-height: 1.4;
	}
	@media (prefers-reduced-motion: no-preference) {
		.waking {
			transition:
				transform 220ms var(--ease-enter),
				opacity 220ms;
		}
		@starting-style {
			.waking {
				opacity: 0;
				transform: translateY(1rem);
			}
		}
	}
	@media (width >= 48rem) {
		.waking {
			bottom: 1.75rem;
		}
	}
</style>

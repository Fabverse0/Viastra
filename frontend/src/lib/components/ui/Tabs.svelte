<script lang="ts" generics="Value extends string">
	let {
		items,
		value,
		label,
		size = 'normal',
		fill = false,
		onchange
	}: {
		items: { value: Value; label: string; count?: number }[];
		value: Value;
		/** What is being chosen, for a screen reader. */
		label: string;
		/** Small is for a filter below other tabs. */
		size?: 'normal' | 'small';
		/** Takes the whole width, with every tab as wide as the others. */
		fill?: boolean;
		onchange: (value: Value) => void;
	} = $props();
</script>

<div class={['tabs', size, fill && 'fill']} role="group" aria-label={label}>
	{#each items as item (item.value)}
		<button
			type="button"
			aria-pressed={item.value === value}
			onclick={() => item.value !== value && onchange(item.value)}
		>
			{item.label}
			{#if item.count}<span class="count">{item.count}</span>{/if}
		</button>
	{/each}
</div>

<style>
	.tabs {
		display: inline-flex;
		max-width: 100%;
		padding: 0.3125rem;
		border-radius: 1.875rem;
		background: color-mix(in srgb, var(--color-button) 61%, transparent);
		box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--color-edge) 85%, transparent);
		overflow-x: auto;
		overscroll-behavior-x: contain;
		scrollbar-width: none;
	}
	.fill {
		display: flex;
	}
	button {
		display: flex;
		flex: none;
		align-items: center;
		justify-content: center;
		gap: 0.5rem;
		min-height: 2.875rem;
		padding-inline: 1.0625rem;
		border-radius: 1.4375rem;
		color: var(--color-ink-soft);
		font-weight: 600;
		white-space: nowrap;
	}
	.fill button {
		flex: 1 0 auto;
	}
	button:active {
		color: var(--color-ink);
		background: color-mix(in srgb, var(--color-raise) 50%, transparent);
	}
	button[aria-pressed='true'] {
		background: var(--color-chosen);
		color: var(--color-ink);
		box-shadow: 0 5px 14px -8px #00000055;
	}
	/* Inside the scrolling strip an outline on the outside would be cut off. */
	button:focus-visible {
		outline-offset: -3px;
	}
	.small {
		padding: 0.25rem;
		background: color-mix(in srgb, var(--color-ink) 7%, transparent);
		box-shadow: none;
	}
	.small button {
		min-height: 2.75rem;
		font-size: 0.9375rem;
	}
	.small button[aria-pressed='true'] {
		box-shadow: none;
	}
	@media (hover: hover) and (pointer: fine) {
		button:hover {
			color: var(--color-ink);
		}
	}
	@media (width < 48rem) {
		button {
			padding-inline: 0.875rem;
			font-size: 0.9375rem;
		}
		.small button {
			font-size: 0.875rem;
		}
	}
	/* Three tabs with long English names fit on the narrowest phone. */
	@media (width < 22.5rem) {
		button {
			padding-inline: 0.5625rem;
		}
	}
</style>

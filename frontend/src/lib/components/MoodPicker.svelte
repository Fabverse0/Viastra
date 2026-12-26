<script lang="ts">
	import type { Mood } from '#lib/api/dailylog.js';
	import { moods } from '#lib/moods.js';

	let {
		value,
		label,
		disabled = false,
		onchoose
	}: {
		value: Mood | null;
		label: string;
		disabled?: boolean;
		/** Gets null when the chosen mood is pressed again. */
		onchoose: (mood: Mood | null) => void;
	} = $props();
</script>

<div role="group" aria-label={label} class="grid grid-cols-5 gap-1">
	{#each moods as mood (mood.value)}
		<button
			type="button"
			aria-pressed={value === mood.value}
			aria-disabled={disabled}
			onclick={() => {
				if (!disabled) onchoose(value === mood.value ? null : mood.value);
			}}
		>
			<i aria-hidden="true" style:height="{0.25 + mood.value * 0.625}rem"></i>
			{mood.label()}
		</button>
	{/each}
</div>

<style>
	button {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: flex-end;
		gap: 0.4375rem;
		min-width: 0;
		height: 6rem;
		padding-bottom: 0.5625rem;
		border-radius: var(--radius-block);
		background: var(--color-wash);
		font-size: 0.8125rem;
		font-weight: 600;
		letter-spacing: -0.03em;
		transition: transform 120ms var(--ease-enter);
	}
	button:active:not([aria-disabled='true']) {
		transform: scale(0.97);
	}
	i {
		width: 1.375rem;
		border-radius: 0.4375rem;
		background: var(--color-line);
	}
	button[aria-pressed='true'] {
		background: var(--color-ink);
		color: var(--color-on-ink);
	}
	button[aria-pressed='true'] i {
		background: var(--color-on-ink);
	}
	@media (hover: hover) and (pointer: fine) {
		button:hover:not([aria-pressed='true'], [aria-disabled='true']) {
			background: color-mix(in srgb, var(--color-ink) 12%, transparent);
		}
	}
</style>

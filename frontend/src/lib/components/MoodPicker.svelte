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

<div role="group" aria-label={label} class="mt-2 grid max-w-sm grid-cols-5 gap-1">
	{#each moods as mood (mood.value)}
		<button
			type="button"
			aria-pressed={value === mood.value}
			aria-disabled={disabled}
			onclick={() => {
				if (!disabled) onchoose(value === mood.value ? null : mood.value);
			}}
			class="flex min-h-14 flex-col items-center justify-center rounded-md border text-xs hover:bg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-foreground aria-pressed:border-foreground aria-pressed:bg-muted aria-pressed:font-semibold"
		>
			<span class="text-xl" aria-hidden="true">{mood.emoji}</span>
			{mood.label()}
		</button>
	{/each}
</div>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import {
		amount,
		formatNumber,
		readNumber,
		twoReadings,
		type NumberLimits
	} from '#lib/numbers.js';
	import { m } from '#lib/paraglide/messages.js';
	import { validity } from '#lib/ui/validity.js';

	let {
		value = $bindable(),
		label,
		limits = amount,
		wrong = m.number_wrong(),
		required = false,
		readonly = false,
		children
	}: {
		/** The text as it was typed. `readNumber` turns it into a number. */
		value: string;
		label: string;
		limits?: NumberLimits;
		/** What is said about a text that is not a number within the limits. */
		wrong?: string;
		required?: boolean;
		readonly?: boolean;
		/** Stands beside the field, such as its button. */
		children?: Snippet;
	} = $props();

	const id = $props.id();
	const number = $derived(readNumber(value, limits));
	const readings = $derived(limits.decimals > 0 ? twoReadings(value) : undefined);
	const problem = $derived.by(() => {
		if (readings) return m.number_ambiguous(readings);
		if (number === undefined) return wrong;
		// The browser takes a space for an answer.
		return required && number === null && value !== '' ? wrong : '';
	});
	const read = $derived(typeof number === 'number' ? formatNumber(number) : '');
</script>

<div>
	<label for={id} class="mb-1.5 block text-sm font-semibold">{label}</label>
	<!-- Not type="number", which reads "15.000" as fifteen and drops "15.000.000". -->
	<div class="flex gap-2">
		<input
			{id}
			class="field tabular-nums"
			inputmode={limits.decimals > 0 ? 'decimal' : 'numeric'}
			autocomplete="off"
			bind:value
			{required}
			{readonly}
			aria-describedby="{id}-read"
			{@attach validity(problem)}
		/>
		{@render children?.()}
	</div>
	<p id="{id}-read" class="mt-1 text-caption text-ink-soft tabular-nums empty:hidden">
		{#if readings}{problem}{:else if read && read !== value.trim()}{m.number_read({
				number: read
			})}{/if}
	</p>
</div>

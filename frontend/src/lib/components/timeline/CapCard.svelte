<script lang="ts">
	import { untrack } from 'svelte';
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import CaretRightIcon from 'phosphor-svelte/lib/CaretRightIcon';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { m } from '#lib/paraglide/messages.js';
	import { shiftMonth } from '#lib/timeline/period.js';
	import CapDays from './CapDays.svelte';

	let { today, selected }: { today: string; selected: string } = $props();
	const current = $derived(today.slice(0, 7));
	// Opens on the month of the day that is shown, for example after going back to it.
	let month = $state(untrack(() => (selected || today).slice(0, 7)));
	const atEnd = $derived(month >= current);
	const title = $derived(
		m.timeline_caps({
			month: new Intl.DateTimeFormat(getLocale() === 'en' ? 'en-GB' : 'id-ID', {
				month: 'long',
				year: month.slice(0, 4) === today.slice(0, 4) ? undefined : 'numeric',
				timeZone: 'UTC'
			}).format(new Date(month + '-01T00:00:00Z'))
		})
	);
</script>

<section class="card">
	<div class="flex items-center gap-2">
		<h2 class="min-w-0 flex-1 text-heading" aria-live="polite">{title}</h2>
		<button
			type="button"
			class="icon-button"
			aria-label={m.timeline_caps_previous()}
			onclick={() => (month = shiftMonth(month, -1))}
		>
			<CaretLeftIcon weight="bold" aria-hidden="true" />
		</button>
		<button
			type="button"
			class="icon-button aria-disabled:opacity-55"
			aria-label={m.timeline_caps_next()}
			aria-disabled={atEnd}
			onclick={() => {
				if (!atEnd) month = shiftMonth(month, 1);
			}}
		>
			<CaretRightIcon weight="bold" aria-hidden="true" />
		</button>
	</div>
	<!-- Keeps its room while another month loads, and never shows one month under another. -->
	<div class="mt-1 min-h-20">
		{#key month}
			<CapDays {month} {today} {selected} />
		{/key}
	</div>
</section>

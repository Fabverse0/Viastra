<script lang="ts">
	import type { Snippet } from 'svelte';
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import CaretRightIcon from 'phosphor-svelte/lib/CaretRightIcon';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { step, viewTitle, views, type View } from '#lib/calendar/range.js';
	import { m } from '#lib/paraglide/messages.js';

	let {
		view,
		date,
		today,
		wide,
		onshow,
		ontoday,
		create
	}: {
		view: View;
		date: string;
		today: string;
		wide: boolean;
		onshow: (change: { view?: View; date?: string }) => void;
		ontoday: () => void;
		/** The button for a new event. */
		create: Snippet;
	} = $props();

	const title = $derived(viewTitle(view, date, today));
	const names: Record<View, () => string> = {
		month: m.calendar_month,
		week: m.calendar_week,
		day: m.calendar_day,
		agenda: m.calendar_agenda
	};
	const arrows = $derived(
		{
			month: { previous: m.calendar_previous_month, next: m.calendar_next_month },
			week: { previous: m.calendar_previous_week, next: m.calendar_next_week },
			agenda: { previous: m.calendar_previous_week, next: m.calendar_next_week },
			day: { previous: m.calendar_previous_day, next: m.calendar_next_day }
		}[view]
	);
</script>

<svelte:head>
	<title>{title} | {m.app_name()}</title>
</svelte:head>

{#snippet tabs()}
	<Tabs
		items={views.map((value) => ({ value, label: names[value]() }))}
		value={view}
		label={m.calendar_view()}
		size={wide ? 'normal' : 'small'}
		fill={!wide}
		onchange={(next: View) => onshow({ view: next })}
	/>
{/snippet}

<div class="header">
	<h1 aria-live="polite">{title}</h1>
	<div class="steps">
		<button
			type="button"
			class="icon-button arrow"
			aria-label={arrows.previous()}
			onclick={() => onshow({ date: step(view, date, -1) })}
		>
			<CaretLeftIcon weight="bold" size="1.25rem" aria-hidden="true" />
		</button>
		<button type="button" class="button" onclick={ontoday}>
			{m.calendar_today()}
		</button>
		<button
			type="button"
			class="icon-button arrow"
			aria-label={arrows.next()}
			onclick={() => onshow({ date: step(view, date, 1) })}
		>
			<CaretRightIcon weight="bold" size="1.25rem" aria-hidden="true" />
		</button>
		{#if !wide}<span class="ml-auto">{@render create()}</span>{/if}
	</div>
	{@render tabs()}
	{#if wide}{@render create()}{/if}
</div>

<style>
	h1 {
		font-size: clamp(1.75rem, 8.4vw, 2.125rem);
		font-weight: 750;
		line-height: 1.08;
		letter-spacing: -0.035em;
		text-wrap: balance;
	}
	.header {
		margin-bottom: 0.875rem;
	}
	.steps {
		display: flex;
		align-items: center;
		gap: 0.375rem;
		/* Below the round buttons in the corner of a phone. */
		clear: both;
		padding-block: 0.875rem 0.625rem;
	}
	.arrow {
		width: 2.75rem;
		min-height: 2.75rem;
		background: var(--color-wash);
		box-shadow: none;
	}
	@media (width >= 48rem) {
		h1 {
			flex: 1 0 100%;
			font-size: 2.25rem;
		}
		.header {
			display: flex;
			flex-wrap: wrap;
			align-items: center;
			gap: 0.75rem 1rem;
			margin-bottom: 1.25rem;
		}
		.steps {
			padding: 0;
		}
	}
	@media (width >= 80rem) {
		.header {
			flex-wrap: nowrap;
		}
		h1 {
			flex: 1;
			min-width: 0;
			font-size: clamp(1.75rem, 2.35vw, 2.75rem);
		}
		.header > :global(:not(h1)) {
			flex: none;
		}
	}
</style>

<script lang="ts">
	import CheckIcon from 'phosphor-svelte/lib/CheckIcon';
	import type { AreaColor } from '#lib/api/areas.js';
	import type { Task } from '#lib/api/tasks.js';
	import { areaTones } from '#lib/areas/look.js';
	import { dayPosition, formatClock } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { clusters, type Finished } from '#lib/tasks/finished.js';

	let {
		finished,
		time,
		timeZone,
		colorOf
	}: {
		finished: Finished[];
		time: Date;
		timeZone: string;
		colorOf: (task: Task) => AreaColor;
	} = $props();

	const HOURS = ['03', '09', '15', '21', '03'];
	let width = $state(600);

	const position = $derived(dayPosition(time, timeZone));
	const clock = $derived(formatClock(time, timeZone));
	const groups = $derived(clusters(finished, 36 / width));
</script>

<div class="line" bind:clientWidth={width} style:--now={position}>
	<p class="sr-only">{m.today_line({ time: clock })}</p>
	<div aria-hidden="true">
		<span class="track"><i></i></span>
		<span class="stem"></span>
		<span class="now">{clock}</span>
		{#each groups as group (group[0].task.id)}
			{const last = $derived(group[group.length - 1])}
			<span
				class="dot"
				style:left="{group[0].position * 100}%"
				style:background={areaTones[colorOf(last.task)].strong}
			>
				{#if group.length > 1}{group.length}{:else}<CheckIcon weight="bold" size="1rem" />{/if}
			</span>
		{/each}
		{#each HOURS as hour, index (index)}
			<span class="hour" style:left="{index * 25}%">{hour}</span>
		{/each}
	</div>
</div>

<style>
	.line {
		position: relative;
		height: 6.25rem;
		margin-inline: 0.625rem;
		font-variant-numeric: tabular-nums;
	}
	.track {
		position: absolute;
		inset: 2.875rem 0 auto;
		height: 0.375rem;
		border-radius: 0.1875rem;
		background: color-mix(in srgb, var(--color-ink) 12%, transparent);
		overflow: hidden;
	}
	.track i {
		display: block;
		height: 100%;
		background: var(--color-ink);
		transform: scaleX(var(--now));
		transform-origin: left;
	}
	.stem {
		position: absolute;
		top: 1.5rem;
		left: calc(var(--now) * 100%);
		width: 2px;
		height: 1.75rem;
		margin-left: -1px;
		background: var(--color-signal);
	}
	/* Stays inside the card early in the morning and late at night. */
	.now {
		position: absolute;
		top: 0;
		left: clamp(1.125rem, var(--now) * 100%, 100% - 1.125rem);
		padding: 0.1875rem 0.6875rem;
		border-radius: 0.875rem;
		background: var(--color-signal);
		color: var(--color-on-ink);
		font-size: 0.875rem;
		font-weight: 700;
		transform: translateX(-50%);
	}
	.dot {
		position: absolute;
		top: 2.0625rem;
		display: grid;
		place-items: center;
		width: 2rem;
		height: 2rem;
		border-radius: 50%;
		box-shadow: 0 0 0 3px var(--color-button);
		color: var(--color-on-ink);
		font-size: 0.875rem;
		font-weight: 700;
		transform: translateX(-50%);
	}
	.hour {
		position: absolute;
		top: 4.625rem;
		color: var(--color-ink-soft);
		font-size: 0.8125rem;
		font-weight: 550;
		transform: translateX(-50%);
	}
</style>

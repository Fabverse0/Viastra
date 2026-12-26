<script lang="ts">
	import type { AreaColor } from '#lib/api/areas.js';
	import type { Task } from '#lib/api/tasks.js';
	import TaskLine from '#lib/components/TaskLine.svelte';
	import Stamp from '#lib/components/ui/Stamp.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { dayItemKey, dayWords, MAX_FOCUS, type DayItem } from '#lib/tasks/day.js';
	import { openFirst } from '#lib/tasks/groups.js';
	import { settling } from '#lib/tasks/settling.svelte.js';

	let {
		items,
		date,
		colorOf,
		onarrange
	}: {
		items: DayItem[];
		date: string;
		colorOf: (task: Task) => AreaColor;
		/** Opens the choice of the focus. */
		onarrange: (day: 'today' | 'tomorrow') => void;
	} = $props();

	const { slide } = settling;
	const isOpen = (item: DayItem) => item.status === 'open' || settling.has(dayItemKey(item));
	const ordered = $derived(openFirst(items, isOpen));
	const lead = $derived(ordered.find(isOpen));
	const done = $derived(items.filter(({ status }) => status === 'done').length);
	const stamped = $derived(!lead && items.length > 0 && done === items.length);
	/** Whether a tick on this page completed the last focus, and not data that was loaded. */
	let landing = $state(false);
</script>

<section class="card-ink focus">
	<div class="flex items-center justify-between gap-3">
		<h2 class="text-caption text-on-ink-soft">{m.today_focus()}</h2>
		{#if items.length > 0}
			<p class="text-caption tabular-nums">
				{m.today_focus_of({ done, total: items.length })}
			</p>
		{/if}
	</div>

	{#if items.length === 0}
		<p class="mt-2 text-focus text-balance">{m.today_focus_choose()}</p>
		<p class="mt-2 text-on-ink-soft">{m.today_focus_hint()}</p>
		<div class="mt-auto pt-6 pb-1">
			<button type="button" class="button-solid" onclick={() => onarrange('today')}>
				{m.today_arrange()}
			</button>
		</div>
	{:else}
		{#if !lead}
			<div class="mt-2 flex items-start justify-between gap-4">
				<div class="min-w-0">
					<p class="text-focus text-balance">
						{stamped ? m.today_focus_all() : m.today_focus_closed()}
					</p>
					<button
						type="button"
						class="button-quiet -ml-3 text-left!"
						onclick={() => onarrange('tomorrow')}
					>
						{m.today_plan_tomorrow()}
					</button>
				</div>
				{#if stamped}<span class="w-30 shrink-0"><Stamp {date} {landing} /></span>{/if}
			</div>
		{/if}
		<ul class="mt-1 flex flex-1 flex-col">
			{#each ordered as item (dayItemKey(item))}
				<li
					animate:slide
					class={[item === lead && 'mb-auto', item === ordered[0] && !lead && 'mt-auto']}
				>
					<TaskLine
						{item}
						color={colorOf(item.task)}
						today={date}
						showDue={false}
						details={dayWords(item, date)}
						lead={item === lead}
						skippable
						ondone={(animated: boolean) => (landing = animated)}
					/>
				</li>
			{/each}
		</ul>
		{#if lead}
			<button
				type="button"
				class={['button-quiet -ml-3 self-start', items.length >= MAX_FOCUS && 'md:hidden']}
				onclick={() => onarrange('today')}
			>
				{m.today_arrange()}
			</button>
		{/if}
	{/if}
</section>

<style>
	.focus {
		display: flex;
		flex-direction: column;
	}
	/* The stamp and a new first focus must not move the page. */
	@media (width >= 48rem) {
		.focus {
			position: sticky;
			top: 6.5rem;
			height: min(100%, 32rem);
			min-height: 22.625rem;
		}
	}
</style>

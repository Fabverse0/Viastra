<script lang="ts">
	import { resolve } from '$app/paths';
	import type { Area } from '#lib/api/areas.js';
	import { getGoal, listGoals } from '#lib/api/goals.js';
	import { listTasks, type Task } from '#lib/api/tasks.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import TaskLine from '#lib/components/TaskLine.svelte';
	import AreaLabel from '#lib/components/ui/AreaLabel.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import Ring from '#lib/components/ui/Ring.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { useResource } from '#lib/data/resource.svelte.js';
	import { formatDate, formatDayOfYear } from '#lib/dates.js';
	import { describeProgress } from '#lib/goals/describe.js';
	import { byAttention, planStatus, ringSegments, timePassed } from '#lib/goals/status.js';
	import { m } from '#lib/paraglide/messages.js';
	import { Places, settling, withHeld } from '#lib/tasks/settling.svelte.js';

	let { date, areas }: { date: string; areas: Area[] } = $props();

	let chosen = $state<string>();
	const goals = useResource(
		async (signal) => (await listGoals({ status: 'active' }, { signal })).goals
	);
	const ordered = $derived(byAttention(goals.data ?? [], date));
	const id = $derived((ordered.find((goal) => goal.id === chosen) ?? ordered[0])?.id);

	const detail = useResource(
		async (signal) => {
			if (!id) return null;
			const goal = await getGoal(id, { signal });
			const milestones = goal.milestones.filter(({ archivedAt }) => archivedAt === null);
			const current = milestones.find(({ completedAt }) => completedAt === null);
			const tasks = current
				? (await listTasks({ milestoneId: current.id, status: 'open', limit: 20 }, { signal }))
						.tasks
				: [];
			return { goal, milestones, current, tasks };
		},
		() => id ?? ''
	);

	const { slide } = settling;
	const places = new Places();
	function openTasks(tasks: Task[], milestoneId: string): Task[] {
		const all = withHeld(tasks, settling.items, ({ task }) => task.milestoneId === milestoneId);
		const byDate = all.sort((one, other) =>
			(one.dueDate ?? '9999').localeCompare(other.dueDate ?? '9999')
		);
		return places.keep(byDate, ({ id }) => id, settling.has);
	}

	const short = (title: string) => (title.length > 28 ? `${title.slice(0, 27).trimEnd()}…` : title);
</script>

<section class="card">
	<div class="flex flex-wrap items-center justify-between gap-x-4">
		<h2 class="text-heading">{m.today_goal()}</h2>
		{#if ordered.length > 0}
			<a class="button-quiet -mr-3" href={resolve('/(app)/goals')}>{m.today_goals_all()}</a>
		{/if}
	</div>
	<ErrorNote error={goals.error} stale={goals.data !== undefined} onretry={goals.reload} />
	{#if goals.data?.length === 0}
		<EmptyState text={m.today_goal_none()}>
			<a class="button" href={resolve('/(app)/goals')}>{m.today_goal_open()}</a>
		</EmptyState>
	{:else}
		{#if ordered.length > 1 && id}
			<div class="mt-2">
				<Tabs
					items={ordered.map((goal) => ({ value: goal.id, label: short(goal.title) }))}
					value={id}
					label={m.today_goal_choose()}
					size="small"
					onchange={(next: string) => (chosen = next)}
				/>
			</div>
		{/if}
		<div class="body">
			<ErrorNote error={detail.error} stale={!!detail.data} onretry={detail.reload} />
			{#if detail.data}
				{const { goal, milestones, current, tasks } = $derived(detail.data)}
				{const area = $derived(areas.find((one) => one.id === goal.areaId))}
				{const status = $derived(planStatus(goal, date))}
				{const finished = $derived(milestones.filter((one) => one.completedAt !== null).length)}
				{const after = $derived(
					milestones.filter((one) => one.completedAt === null && one.id !== current?.id).slice(0, 2)
				)}
				<div class="split">
					<div class="flex flex-col items-center gap-3 text-center">
						<Ring
							progress={goal.progress}
							segments={ringSegments(milestones)}
							label={describeProgress(goal)}
						>
							{#if goal.progressType === 'auto' && milestones.length > 0}
								<b class="number">{finished}</b>
								<span class="mt-1 text-caption text-muted-foreground">
									{m.goal_of_milestones({ total: milestones.length })}
								</span>
							{:else if goal.progress !== null}
								<b class="number">{Math.round(goal.progress)}%</b>
							{/if}
						</Ring>
						{#if status}
							<p class={status === 'behind' ? 'chip-late' : 'chip'}>
								{status === 'behind' ? m.goal_behind() : m.goal_on_track()}
							</p>
							<p class="max-w-60 text-caption text-balance text-muted-foreground">
								{goal.endDate < date
									? m.goal_end_passed()
									: m.goal_pace({ percent: goal.progress ?? 0, time: timePassed(goal, date) })}
							</p>
						{/if}
					</div>
					<div class="min-w-0">
						<h3 class="text-goal wrap-anywhere">
							<a
								class="underline-offset-4 hover:underline"
								href={resolve('/(app)/goals/[id]', { id: goal.id })}
							>
								{goal.title}
							</a>
						</h3>
						<div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-caption">
							<AreaLabel {area} />
							<span class="text-muted-foreground">
								{m.today_goal_until({ date: formatDate(goal.endDate) })}
							</span>
						</div>
						{#if current}
							{const items = $derived(openTasks(tasks, current.id))}
							<div class="mt-5 border-t border-hairline pt-4">
								<div class="flex flex-wrap items-baseline justify-between gap-x-3">
									<h4 class="text-heading wrap-anywhere">{current.title}</h4>
									{#if current.dueDate}
										<p class="text-caption text-muted-foreground">
											{m.today_goal_until({ date: formatDayOfYear(current.dueDate) })}
										</p>
									{/if}
								</div>
								<ul>
									{#each items.slice(0, 5) as task (task.id)}
										<li animate:slide>
											<TaskLine
												item={{ task, occurrenceDate: null, status: 'open' }}
												color={area?.color}
												today={date}
											/>
										</li>
									{:else}
										<li class="py-3 text-muted-foreground">{m.today_goal_no_tasks()}</li>
									{/each}
								</ul>
								{#if items.length > 5}
									<a
										class="button-quiet -ml-3"
										href={resolve('/(app)/goals/[id]', { id: goal.id })}
									>
										{m.task_more({ count: items.length - 5 })}
									</a>
								{/if}
							</div>
						{:else}
							<p class="mt-5 border-t border-hairline pt-4 text-muted-foreground">
								{milestones.length > 0 ? m.today_goal_all_done() : m.today_goal_no_milestones()}
							</p>
						{/if}
						{#if after.length > 0}
							<h4 class="mt-4 text-caption text-muted-foreground">{m.milestone_after()}</h4>
							<ul>
								{#each after as milestone (milestone.id)}
									<li class="flex items-baseline justify-between gap-3 py-1.5 font-medium">
										<span class="min-w-0 wrap-anywhere">{milestone.title}</span>
										{#if milestone.dueDate}
											<span class="shrink-0 text-caption text-muted-foreground">
												{formatDayOfYear(milestone.dueDate)}
											</span>
										{/if}
									</li>
								{/each}
							</ul>
						{/if}
					</div>
				</div>
			{:else if detail.error === undefined && goals.error === undefined}
				<!-- About as high as a goal, so that the page keeps its place while another one loads. -->
				<p role="status" class="min-h-100 text-muted-foreground">{m.loading()}</p>
			{/if}
		</div>
	{/if}
</section>

<style>
	.body {
		container-type: inline-size;
		padding-top: 1rem;
	}
	.split {
		display: grid;
		gap: 1.5rem;
	}
	.number {
		font-size: 3.25rem;
		font-weight: 750;
		line-height: 1;
		letter-spacing: -0.045em;
	}
	@container (width >= 34rem) {
		.split {
			grid-template-columns: 15rem minmax(0, 1fr);
			gap: 2rem;
		}
	}
</style>

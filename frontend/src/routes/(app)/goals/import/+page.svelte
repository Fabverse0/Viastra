<script lang="ts">
	import { tick } from 'svelte';
	import { resolve } from '$app/paths';
	import {
		hasGoalImportProblems,
		importGoals,
		type GoalImportIssue,
		type GoalImportResult
	} from '#lib/api/goal-import.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import PageTitle from '#lib/components/PageTitle.svelte';
	import { Action } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { progressTypes } from '#lib/goals/describe.js';
	import { issueText } from '#lib/goals/import-issues.js';
	import { m } from '#lib/paraglide/messages.js';

	const action = new Action();
	const maxBytes = 200 * 1024;
	let markdown = $state('');
	/** The text as it came from a file, which can be opened again. */
	let opened = $state('');
	/** Belongs to the text as it is now, because editing the text removes it. */
	let result = $state.raw<GoalImportResult>();
	let fileError = $state<() => string>();
	let heading = $state<HTMLElement>();

	const unsaved = $derived(
		markdown.trim() !== '' &&
			(result === undefined || (result.dryRun && result.summary.goalsCreated > 0))
	);
	guardUnsaved(() => unsaved);

	const problems = $derived(
		hasGoalImportProblems(action.error) ? action.error.details.problems : undefined
	);

	function edit(text: string) {
		markdown = text;
		result = undefined;
		action.error = undefined;
	}

	async function open(event: Event & { currentTarget: HTMLInputElement }) {
		const input = event.currentTarget;
		const file = input.files?.[0];
		if (!file) return;
		fileError = undefined;
		if (file.size > maxBytes) {
			fileError = m.error_document_size;
		} else {
			try {
				const text = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer());
				if (!unsaved || markdown === opened || confirm(m.import_replace())) {
					edit(text);
					opened = markdown;
				}
			} catch {
				fileError = m.import_file_unreadable;
			}
		}
		// So that the same file can be chosen again after it was corrected.
		input.value = '';
	}

	/** A failed import keeps its preview, so that it can be sent again. */
	async function send(dryRun: boolean) {
		const succeeded = await action.run(async () => {
			result = await importGoals({ markdown, dryRun });
		});
		if (!succeeded) {
			if (dryRun) result = undefined;
			return;
		}
		await tick();
		// The button that was used may be gone, and the answer is further down the page.
		heading?.focus();
	}

	function check(event: SubmitEvent) {
		event.preventDefault();
		void send(true);
	}
</script>

{#snippet issues(list: GoalImportIssue[])}
	<ul class="mt-2 list-disc pl-5">
		{#each list as issue, index (index)}
			<li class="py-1 wrap-anywhere">
				{m.import_line({ line: issue.line, text: issueText(issue.code) })}
			</li>
		{/each}
	</ul>
{/snippet}

<div class="max-w-2xl">
	<a
		class="inline-flex min-h-11 items-center underline underline-offset-4"
		href={resolve('/(app)/goals')}
	>
		{m.goal_back()}
	</a>
	<PageTitle title={m.import_title()} />
	<p class="mt-2">{m.import_intro()}</p>

	<form onsubmit={check} class="mt-4">
		<fieldset disabled={action.pending} class="min-w-0 space-y-4">
			<div>
				<label for="import-file">{m.import_file()}</label>
				<input
					id="import-file"
					type="file"
					accept=".md,.markdown,.txt,text/markdown,text/plain"
					class="field"
					onchange={open}
				/>
				<div role="alert">
					{#if fileError}
						<p class="mt-1 text-destructive">{fileError()}</p>
					{/if}
				</div>
			</div>
			<div>
				<label for="import-text">{m.import_text()}</label>
				<textarea
					id="import-text"
					class="field font-mono"
					rows="12"
					required
					spellcheck="false"
					bind:value={() => markdown, edit}></textarea>
			</div>
		</fieldset>
		<button class="button mt-4 aria-disabled:opacity-60" aria-disabled={action.pending}>
			{action.pending ? m.loading() : m.import_check()}
		</button>
	</form>

	<div role="alert">
		{#if problems}
			<h2 class="mt-6 text-lg font-semibold">{m.import_problems()}</h2>
			{@render issues(problems)}
		{/if}
	</div>
	{#if !problems}<ErrorNote error={action.error} />{/if}

	{#if result}
		{const { summary, areas, warnings, dryRun } = $derived(result)}
		<section class="mt-8">
			<h2 bind:this={heading} tabindex="-1" class="text-lg font-semibold">
				{dryRun ? m.import_preview() : m.import_result()}
			</h2>
			<p class="mt-2">
				{m.import_summary({
					goals: summary.goalsCreated,
					milestones: summary.milestonesCreated,
					areas: summary.areasCreated,
					skipped: summary.goalsSkipped
				})}
			</p>
			{#if dryRun}
				{#if summary.goalsCreated > 0}
					<button
						type="button"
						class="button mt-4 aria-disabled:opacity-60"
						aria-disabled={action.pending}
						onclick={() => void send(false)}
					>
						{m.import_save()}
					</button>
				{:else}
					<p class="mt-2">{m.import_nothing()}</p>
				{/if}
			{/if}
			{#if warnings.length > 0}
				<h3 class="mt-6 font-semibold">{m.import_warnings()}</h3>
				{@render issues(warnings)}
			{/if}
			{#each areas as area, index (index)}
				<h3 class="mt-6 font-semibold wrap-anywhere">
					{area.status === 'created' ? m.import_new_area({ name: area.name }) : area.name}
				</h3>
				<ul>
					{#each area.goals as goal (goal.title)}
						<li class="border-b py-2">
							<p class="wrap-anywhere">{goal.title}</p>
							<p class="text-sm text-muted-foreground">
								{#if goal.status === 'skipped'}
									{m.import_skipped()}
								{:else}
									{progressTypes.find(({ value }) => value === goal.progressType)?.label()} ·
									{m.import_milestone_count({ count: goal.milestones.length })}
								{/if}
							</p>
						</li>
					{/each}
				</ul>
			{/each}
		</section>
	{/if}
</div>

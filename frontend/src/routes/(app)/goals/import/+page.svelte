<script lang="ts">
	import { tick } from 'svelte';
	import CaretLeftIcon from 'phosphor-svelte/lib/CaretLeftIcon';
	import { resolve } from '$app/paths';
	import {
		hasGoalImportProblems,
		importGoals,
		type GoalImportIssue,
		type GoalImportResult
	} from '#lib/api/goal-import.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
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
	/** The text that was checked or imported last. Its answer says nothing about another text. */
	let sent = $state('');
	let answer = $state.raw<GoalImportResult>();
	const result = $derived(sent === markdown ? answer : undefined);
	const error = $derived(sent === markdown ? action.error : undefined);
	let reading = $state(false);
	const busy = $derived(action.pending || reading);
	let fileError = $state<() => string>();
	let heading = $state<HTMLElement>();

	const unsaved = $derived(
		markdown.trim() !== '' &&
			(result === undefined || (result.dryRun && result.summary.goalsCreated > 0))
	);
	guardUnsaved(() => unsaved);

	const problems = $derived(hasGoalImportProblems(error) ? error.details.problems : undefined);

	function edit(text: string) {
		markdown = text;
		answer = undefined;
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
			reading = true;
			try {
				const text = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer());
				if (!unsaved || markdown === opened || confirm(m.import_replace())) {
					edit(text);
					opened = markdown;
				}
			} catch {
				fileError = m.import_file_unreadable;
			} finally {
				reading = false;
			}
		}
		// So that the same file can be chosen again after it was corrected.
		input.value = '';
	}

	/** A failed import keeps its preview, so that it can be sent again. */
	async function send(dryRun: boolean) {
		if (busy) return;
		const text = (sent = markdown);
		const succeeded = await action.run(async () => {
			answer = await importGoals({ markdown: text, dryRun });
		});
		if (!succeeded) {
			if (dryRun) answer = undefined;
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
			<li class="py-1 text-pretty wrap-anywhere">
				{m.import_line({ line: issue.line, text: issueText(issue.code) })}
			</li>
		{/each}
	</ul>
{/snippet}

<a class="button-quiet mb-1 -ml-3" href={resolve('/(app)/goals')}>
	<CaretLeftIcon weight="bold" size="1.125rem" aria-hidden="true" />
	{m.goal_back()}
</a>
<PageHeader title={m.import_title()} />

<div class="grid items-start gap-3.5 md:grid-cols-2">
	<section class="card" aria-labelledby="import-document">
		<h2 id="import-document" class="text-heading">{m.import_step_document()}</h2>
		<p class="mt-1.5 text-pretty text-ink-soft">{m.import_intro()}</p>
		<form onsubmit={check} class="mt-5">
			<fieldset disabled={busy} class="min-w-0 space-y-4">
				<div>
					<label for="import-file" class="mb-1.5 block text-sm font-semibold">
						{m.import_file()}
					</label>
					<input
						id="import-file"
						type="file"
						accept=".md,.markdown,.txt,text/markdown,text/plain"
						class="field file:mr-3 file:font-semibold"
						onchange={open}
					/>
					<div role="alert">
						{#if fileError}<p class="mt-1.5 text-late">{fileError()}</p>{/if}
					</div>
				</div>
				<div>
					<label for="import-text" class="mb-1.5 block text-sm font-semibold">
						{m.import_text()}
					</label>
					<textarea
						id="import-text"
						class="field"
						rows="8"
						required
						spellcheck="false"
						bind:value={() => markdown, edit}></textarea>
				</div>
			</fieldset>
			<button
				class={[
					result?.dryRun && result.summary.goalsCreated > 0 ? 'button' : 'button-solid',
					'mt-4 w-full'
				]}
				aria-disabled={busy}
			>
				{busy ? m.loading() : m.import_check()}
			</button>
		</form>
		<div role="alert">
			{#if problems}
				<h2 class="mt-6 font-bold">{m.import_problems()}</h2>
				{@render issues(problems)}
			{/if}
		</div>
		{#if !problems}<ErrorNote {error} />{/if}
	</section>

	{#if result}
		{const { summary, areas, warnings, dryRun } = $derived(result)}
		<section class="card">
			<h2 bind:this={heading} tabindex="-1" class="text-heading">
				{dryRun ? m.import_step_check() : m.import_step_done()}
			</h2>
			<p class="mt-1.5 text-pretty text-ink-soft">
				{(summary.goalsSkipped > 0 ? m.import_summary : m.import_summary_new)({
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
						class="button-solid mt-4 w-full"
						aria-disabled={busy}
						onclick={() => void send(false)}
					>
						{m.import_save()}
					</button>
				{:else}
					<p class="mt-3 font-semibold">{m.import_nothing()}</p>
				{/if}
			{/if}
			{#if warnings.length > 0}
				<h3 class="mt-6 font-bold">{m.import_warnings()}</h3>
				{@render issues(warnings)}
			{/if}
			{#each areas as area, index (index)}
				<h3 class="mt-6 flex flex-wrap items-center gap-2 font-bold">
					<span class="min-w-0 wrap-anywhere">{area.name}</span>
					{#if area.status === 'created'}<span class="chip">{m.import_area_new()}</span>{/if}
				</h3>
				<ul class="mt-1">
					{#each area.goals as goal (goal.title)}
						<li class={['py-1.5', goal.status === 'skipped' && 'text-ink-soft']}>
							<p class="text-task wrap-anywhere">{goal.title}</p>
							<p class="text-caption text-ink-soft">
								{#if goal.status === 'skipped'}
									{m.import_skipped()}
								{:else}
									{progressTypes.find(({ value }) => value === goal.progressType)?.label()}
									{#if goal.milestones.length > 0}
										· {m.import_milestone_count({ count: goal.milestones.length })}
									{/if}
								{/if}
							</p>
						</li>
					{/each}
				</ul>
			{/each}
		</section>
	{/if}
</div>

<script lang="ts">
	import { hasDataImportProblems } from '#lib/api/data-import.js';
	import { exportData } from '#lib/api/export.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import { issueText, settingsError, tables } from '#lib/settings/labels.js';
	import { Restore } from '#lib/settings/restore.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	let {
		canRestore,
		onrestored,
		restored
	}: { canRestore: () => boolean; onrestored: () => Promise<void>; restored: boolean } = $props();
	const download = new Action();
	const restore = new Restore();
	let downloaded = $state(false);
	const problems = $derived(
		hasDataImportProblems(restore.action.error) ? restore.action.error.details : undefined
	);

	async function saveCopy() {
		if (download.pending) return;
		downloaded = false;
		downloaded = await download.run(async () => {
			const { blob, fileName } = await exportData();
			const link = document.createElement('a');
			link.href = URL.createObjectURL(blob);
			link.download = fileName;
			link.click();
			setTimeout(() => URL.revokeObjectURL(link.href), 60000);
		});
	}

	async function confirmRestore() {
		if (await restore.confirm(canRestore)) await onrestored();
	}

	export function busy() {
		return restore.confirming;
	}
</script>

<section class="card grid min-w-0 gap-4">
	<h2 class="text-heading">{m.data_heading()}</h2>
	<div class="grid justify-items-start gap-3">
		<p class="text-ink-soft">{m.data_export_note()}</p>
		<p class="text-ink-soft">{m.data_left_out()}</p>
		<button type="button" class="button" aria-disabled={download.pending} onclick={saveCopy}>
			{download.pending ? m.data_exporting() : m.data_export()}
		</button>
		<div role="status">
			{#if downloaded}{m.data_downloaded()}{/if}
		</div>
		<p role="alert" class="text-destructive">
			{download.error ? settingsError(download.error) : ''}
		</p>
	</div>
	<div class="grid min-w-0 gap-3">
		<h3 class="font-bold">{m.data_restore()}</h3>
		<p class="text-ink-soft">{m.data_restore_note()}</p>
		<label class="grid min-w-0 gap-1 text-caption">
			{m.data_file()}
			<input
				type="file"
				class="field file:mr-2 file:font-semibold"
				accept=".zip,.json,application/zip,application/json"
				disabled={restore.action.pending}
				onchange={(e) => restore.choose(e.currentTarget.files?.[0])}
			/>
		</label>
		<button
			class="button justify-self-start"
			type="button"
			onclick={() => restore.check()}
			aria-disabled={!restore.file || restore.action.pending}
		>
			{restore.action.pending && !restore.confirming ? m.data_checking() : m.data_preview()}
		</button>
		<div role="alert">
			{#if restore.action.error}
				<p class="text-destructive">{settingsError(restore.action.error)}</p>
				{#if problems}
					<ul class="list-disc pl-5 text-sm">
						{#each problems.problems as issue, i (i)}
							<li>{issueText(issue)}</li>
						{/each}
					</ul>
					{#if problems.hasMore}<p>{m.data_more()}</p>{/if}
				{/if}
			{/if}
		</div>
		<div role="status">
			{#if restore.confirming}{m.data_restoring()}{:else if restore.preview}{m.data_ready()}{:else if restored && !restore.file}{m.data_done()}
				{m.data_set_up()}{/if}
		</div>
		{#if restore.preview}
			{const { counts } = $derived(restore.preview.report)}
			{const rows = $derived(
				Object.entries(tables).map(([key, label]) => ({
					key,
					label: label(),
					count: counts[key as keyof typeof tables]
				}))
			)}
			{const none = $derived(rows.filter((row) => !row.count).map((row) => row.label))}
			<dl class="grid gap-1 text-sm">
				{#each rows.filter((row) => row.count) as row (row.key)}
					<div class="flex justify-between gap-3">
						<dt>{row.label}</dt>
						<dd class="font-semibold tabular-nums">{row.count.toLocaleString(getLocale())}</dd>
					</div>
				{/each}
			</dl>
			{#if none.length}
				<p class="text-caption text-ink-soft">{m.data_none({ items: none.join(', ') })}</p>
			{/if}
			<p>{m.data_replace()}</p>
			<p>{m.data_set_up()}</p>
			<button
				class="button button-solid"
				type="button"
				onclick={confirmRestore}
				aria-disabled={restore.action.pending}
			>
				{m.data_confirm()}
			</button>
		{/if}
	</div>
</section>

<script lang="ts">
	import {
		importData,
		hasDataImportProblems,
		type DataImportResult
	} from '#lib/api/data-import.js';
	import { exportData } from '#lib/api/export.js';
	import { Action } from '#lib/data/resource.svelte.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import { issueText, settingsError, tables } from '#lib/settings/labels.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	let {
		canRestore,
		onrestored,
		restored
	}: { canRestore: () => boolean; onrestored: () => Promise<void>; restored: boolean } = $props();
	const download = new Action();
	const restore = new Action();
	let downloaded = $state(false);
	let file = $state.raw<File>();
	let preview = $state.raw<DataImportResult>();
	let confirming = $state(false);
	const problems = $derived(
		hasDataImportProblems(restore.error) ? restore.error.details : undefined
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

	function choose(next?: File) {
		file = next;
		preview = undefined;
		restore.error = undefined;
	}

	async function check() {
		const source = file;
		if (!source || restore.pending) return;
		preview = undefined;
		await restore.run(async () => {
			const report = await importData(source);
			if (source === file && report.dryRun) preview = report;
		});
	}

	async function confirmRestore() {
		const source = file;
		if (!source || restore.pending || !preview?.dryRun || !canRestore()) return;
		confirming = true;
		const ok = await restore.run(async () => {
			const result = await importData(source, { dryRun: false });
			if (result.dryRun) throw new Error('Import was not committed');
		});
		preview = undefined;
		if (ok) await onrestored();
		confirming = false;
	}
	export function busy() {
		return confirming;
	}
</script>

<section class="card grid min-w-0 gap-4">
	<h2>{m.data_heading()}</h2>
	<div class="grid justify-items-start gap-3">
		<p class="text-ink-soft">{m.data_export_note()}</p>
		<button type="button" class="button" aria-disabled={download.pending} onclick={saveCopy}>
			{download.pending ? m.data_exporting() : m.data_export()}
		</button>
		<div role="status">
			{#if downloaded}{m.data_downloaded()}{/if}
		</div>
		<ErrorNote error={download.error} />
	</div>
	<div class="grid min-w-0 gap-3">
		<h3 class="font-bold">{m.data_restore()}</h3>
		<p class="text-ink-soft">{m.data_restore_note()}</p>
		<label class="grid min-w-0 gap-1 text-sm font-semibold">
			{m.data_file()}
			<input
				type="file"
				class="field file:mr-2 file:font-semibold"
				accept=".zip,.json,application/zip,application/json"
				disabled={restore.pending}
				onchange={(e) => choose(e.currentTarget.files?.[0])}
			/>
		</label>
		<button
			class="button justify-self-start"
			type="button"
			onclick={check}
			aria-disabled={!file || restore.pending}
		>
			{restore.pending && !confirming ? m.data_checking() : m.data_preview()}
		</button>
		<div role="alert">
			{#if restore.error}
				<p class="text-destructive">{settingsError(restore.error)}</p>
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
			{#if confirming}{m.data_restoring()}{:else if preview}{m.data_ready()}{:else if restored && !file}{m.data_done()}{/if}
		</div>
		{#if preview}
			<dl class="grid gap-1 text-sm">
				{#each Object.entries(tables) as [key, label] (key)}
					<div class="flex justify-between gap-3">
						<dt>{label()}</dt>
						<dd class="font-semibold tabular-nums">
							{preview.counts[key as keyof typeof tables].toLocaleString(getLocale())}
						</dd>
					</div>
				{/each}
			</dl>
			<p>{m.data_replace()}</p>
			<button
				class="button button-solid"
				type="button"
				onclick={confirmRestore}
				aria-disabled={confirming}
			>
				{m.data_confirm()}
			</button>
		{/if}
	</div>
</section>

<script lang="ts">
	import { resolve } from '$app/paths';
	import { importNotion } from '#lib/api/notion-import.js';
	import { formatNumber } from '#lib/numbers.js';
	import { m } from '#lib/paraglide/messages.js';
	import { FileImport } from '#lib/settings/file-import.svelte.js';
	import { lostParts, notionError, reasons } from '#lib/settings/notion.js';

	const notion = new FileImport(importNotion);

	export function busy() {
		return notion.confirming;
	}
</script>

{#snippet row(label: string, count: number)}
	<div class="flex justify-between gap-3">
		<dt class="min-w-0">{label}</dt>
		<dd class="font-semibold tabular-nums">{formatNumber(count)}</dd>
	</div>
{/snippet}

<section class="card grid min-w-0 gap-3">
	<h2 class="text-heading">{m.notion_title()}</h2>
	<p class="text-ink-soft">{m.notion_note()}</p>
	<p class="text-ink-soft">{m.notion_note_files()}</p>
	<label class="grid min-w-0 gap-1 text-caption">
		{m.notion_file()}
		<input
			type="file"
			class="field file:mr-2 file:font-semibold"
			accept=".zip,application/zip"
			disabled={notion.action.pending}
			onchange={(event) => notion.choose(event.currentTarget.files?.[0])}
		/>
	</label>
	<button
		type="button"
		class="button justify-self-start"
		aria-disabled={!notion.file || notion.action.pending}
		onclick={() => notion.check()}
	>
		{notion.action.pending && !notion.confirming ? m.data_checking() : m.data_preview()}
	</button>
	<p role="alert" class="text-destructive">
		{notion.action.error ? notionError(notion.action.error) : ''}
	</p>
	<div role="status">
		{#if notion.confirming}
			{m.notion_importing()}
		{:else if notion.preview}
			{m.notion_ready()}
		{:else if notion.done}
			{notion.done.notes === 1
				? m.notion_done_one()
				: m.notion_done({ count: formatNumber(notion.done.notes) })}
		{/if}
	</div>
	{#if notion.done && !notion.confirming}
		<a class="button justify-self-start" href={resolve('/(app)/notes')}>{m.notion_open()}</a>
	{/if}
	{#if notion.preview}
		{const { report } = $derived(notion.preview)}
		<dl class="grid gap-1 text-sm">
			{@render row(m.notion_new(), report.notes)}
			{#if report.fromDatabases}{@render row(m.notion_rows(), report.fromDatabases)}{/if}
			{#if report.existing}{@render row(m.notion_existing(), report.existing)}{/if}
			{#each lostParts(report) as { key, label, count } (key)}{@render row(label, count)}{/each}
		</dl>
		{#if report.titles.length}
			<p class="text-caption text-ink-soft">
				{m.notion_examples({ titles: report.titles.join(', ') })}
			</p>
		{/if}
		{#if report.leftOutTotal}
			<details class="min-w-0 text-sm">
				<summary class="min-h-11 content-center font-semibold">
					{m.notion_left_out({ count: formatNumber(report.leftOutTotal) })}
				</summary>
				<ul class="max-h-60 list-disc overflow-y-auto pl-5">
					{#each report.leftOut as { name, reason }, i (i)}
						<li><span class="font-semibold">{name}</span>: {reasons[reason]()}</li>
					{/each}
				</ul>
				{#if report.leftOutTotal > report.leftOut.length}
					<p class="mt-2">{m.notion_left_out_more({ count: report.leftOut.length })}</p>
				{/if}
			</details>
		{/if}
		{#if report.notes}
			<button
				type="button"
				class="button button-solid"
				aria-disabled={notion.action.pending}
				onclick={() => notion.confirm()}
			>
				{report.notes === 1
					? m.notion_confirm_one()
					: m.notion_confirm({ count: formatNumber(report.notes) })}
			</button>
		{:else}
			<p>{m.notion_nothing()}</p>
		{/if}
	{/if}
</section>

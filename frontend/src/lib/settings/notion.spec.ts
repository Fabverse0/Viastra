import { expect, it, vi } from 'vitest';
import { ApiError } from '#lib/api/client.js';
import type { NotionImportResult } from '#lib/api/notion-import.js';
import { watch } from '#lib/data/resource.svelte.js';
import { m } from '#lib/paraglide/messages.js';
import { FileImport } from './file-import.svelte';
import { lostParts, notionError } from './notion';

const report: NotionImportResult = {
	dryRun: true,
	notes: 3,
	fromDatabases: 0,
	existing: 0,
	images: 0,
	files: 0,
	brokenLinks: 0,
	repaired: 0,
	titles: [],
	leftOut: [],
	leftOutTotal: 0
};

it('only mentions what is lost', () => {
	expect(lostParts(report)).toEqual([]);
	expect(lostParts({ ...report, images: 2, brokenLinks: 1 })).toEqual([
		{ key: 'images', label: m.notion_images(), count: 2 },
		{ key: 'brokenLinks', label: m.notion_broken(), count: 1 }
	]);
});

it('tells which file is needed instead of naming that of Viastra', () => {
	const refused = (code: string) => notionError(new ApiError('http', 422, code));
	expect(refused('unsupported_format')).toBe(m.notion_wrong_format());
	expect(refused('invalid_file')).toBe(m.notion_invalid());
	expect(refused('file_too_large')).toBe(m.notion_large());
	expect(refused('something_else')).toBe(m.error_refused());
	expect(notionError(new ApiError('network'))).toBe(m.error_network());
});

it('keeps the report of the import until another file is picked', async () => {
	const send = vi.fn((_file: Blob, options?: { dryRun?: boolean }) =>
		Promise.resolve({ ...report, dryRun: options?.dryRun !== false })
	);
	const notion = new FileImport(send);
	notion.choose(new Blob(['a']));
	await notion.check();
	expect(notion.done).toBeUndefined();
	expect(await notion.confirm()).toBe(true);
	expect(notion.done).toMatchObject({ dryRun: false, notes: 3 });
	notion.choose(new Blob(['b']));
	expect(notion.done).toBeUndefined();
});

it('can import as soon as the preview is there, while the page still loads again', async () => {
	const send = vi.fn((_file: Blob, options?: { dryRun?: boolean }) =>
		Promise.resolve({ ...report, dryRun: options?.dryRun !== false })
	);
	const notion = new FileImport(send);
	let finish!: () => void;
	const stop = watch(() => new Promise((resolve) => (finish = resolve)));
	notion.choose(new Blob(['a']));
	const checking = notion.check();
	await vi.waitFor(() => expect(notion.preview).toBeDefined());
	const importing = notion.confirm();
	expect(send).toHaveBeenCalledTimes(2);
	stop();
	finish();
	await Promise.all([checking, importing]);
});

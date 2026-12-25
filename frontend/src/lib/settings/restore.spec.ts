import { describe, expect, it, vi } from 'vitest';
import type { DataImportResult } from '#lib/api/data-import.js';
import { Restore } from './restore.svelte';

const report = (dryRun: boolean) => ({ dryRun, counts: {} }) as DataImportResult;
const server = () =>
	vi.fn((_file: Blob, options?: { dryRun?: boolean }) =>
		Promise.resolve(report(options?.dryRun !== false))
	);
const first = new Blob(['first']);
const second = new Blob(['second']);

describe('restoring a file', () => {
	it('restores the previewed file, and only after the preview', async () => {
		const send = server();
		const restore = new Restore(send);
		restore.choose(first);
		expect(await restore.confirm(() => true)).toBe(false);
		expect(send).not.toHaveBeenCalled();

		await restore.check();
		expect(await restore.confirm(() => true)).toBe(true);
		expect(send.mock.calls).toEqual([[first], [first, { dryRun: false }]]);
		expect(restore.preview).toBeUndefined();
	});

	it('forgets the preview when another file is picked', async () => {
		const send = server();
		const restore = new Restore(send);
		restore.choose(first);
		await restore.check();
		restore.choose(second);
		expect(restore.preview).toBeUndefined();
		expect(await restore.confirm(() => true)).toBe(false);
		expect(send).toHaveBeenCalledTimes(1);
	});

	it('ignores a preview that arrives after another file was picked', async () => {
		let answer!: (result: DataImportResult) => void;
		const restore = new Restore(() => new Promise((resolve) => (answer = resolve)));
		restore.choose(first);
		const checking = restore.check();
		restore.choose(second);
		answer(report(true));
		await checking;
		expect(restore.preview).toBeUndefined();
	});

	it('sends nothing when the user says no', async () => {
		const send = server();
		const restore = new Restore(send);
		restore.choose(first);
		await restore.check();
		expect(await restore.confirm(() => false)).toBe(false);
		expect(send).toHaveBeenCalledTimes(1);
		expect(restore.preview).toBeDefined();
	});
});

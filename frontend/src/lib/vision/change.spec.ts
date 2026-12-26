import { beforeEach, describe, expect, it, vi } from 'vitest';
import * as api from '#lib/api/manifesting.js';
import type { VisionItem, Wish } from '#lib/api/manifesting.js';
import { Action } from '#lib/data/resource.svelte.js';
import { toast } from '#lib/ui/toast.svelte.js';
import { archiveVisionItem, fulfil } from './change';

vi.mock('#lib/api/manifesting.js');

const zone = 'Asia/Jakarta';
const bought = { id: 'w1', title: 'Sepeda', fulfilledAt: '2026-12-11T05:00:00Z' } as Wish;
const open = { ...bought, fulfilledAt: null };
const question = vi.fn((text: string) => text !== '');
const accept = vi.fn();

beforeEach(() => {
	vi.resetAllMocks();
	vi.stubGlobal('confirm', question);
});

describe('fulfil', () => {
	it('names the date before it is lost, and keeps it when the answer is no', async () => {
		question.mockReturnValue(false);
		await fulfil(new Action(), bought, false, accept, zone);
		expect(question.mock.calls[0][0]).toContain('11 Des 2026');
		expect(api.patchWish).not.toHaveBeenCalled();

		question.mockReturnValue(true);
		await fulfil(new Action(), bought, false, accept, zone);
		expect(api.patchWish).toHaveBeenCalledWith('w1', { fulfilled: false });
	});

	it('does not ask before marking, which can be undone', async () => {
		vi.mocked(api.patchWish).mockResolvedValue(bought);
		await fulfil(new Action(), open, true, accept, zone);
		expect(question).not.toHaveBeenCalled();
		expect(accept).toHaveBeenCalledWith(bought);
	});
});

describe('archiveVisionItem', () => {
	const items = ['a', 'b', 'c'].map((id) => ({ id, title: id }) as VisionItem);

	it('puts the item back in its place when it is undone', async () => {
		const show = vi.spyOn(toast, 'show');
		vi.mocked(api.listVisionItems).mockResolvedValue({ items });
		vi.mocked(api.reorderVisionItems).mockResolvedValue();
		expect(await archiveVisionItem(new Action(), items[0], accept)).toBe(true);
		expect(api.patchVisionItem).toHaveBeenCalledWith('a', { archived: true });

		await show.mock.calls[0][0].undo?.();
		expect(api.patchVisionItem).toHaveBeenLastCalledWith('a', { archived: false });
		expect(api.reorderVisionItems).toHaveBeenCalledWith(['a', 'b', 'c']);
	});

	it('still archives and restores when the order is unknown or outdated', async () => {
		const show = vi.spyOn(toast, 'show');
		vi.mocked(api.listVisionItems).mockRejectedValueOnce(new Error('offline'));
		expect(await archiveVisionItem(new Action(), items[0], accept)).toBe(true);
		await show.mock.calls[0][0].undo?.();
		expect(api.reorderVisionItems).not.toHaveBeenCalled();

		vi.mocked(api.listVisionItems).mockResolvedValue({ items });
		vi.mocked(api.reorderVisionItems).mockRejectedValue(new Error('order_outdated'));
		await archiveVisionItem(new Action(), items[0], accept);
		await expect(show.mock.calls[1][0].undo?.()).resolves.toBeUndefined();
	});
});

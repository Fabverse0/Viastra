import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '#lib/api/client.js';
import { errorText } from '#lib/errors.js';
import { Toasts } from './toast.svelte';

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe('Toasts', () => {
	it('shows a message for seven seconds', () => {
		const toasts = new Toasts();
		toasts.show({ text: 'Selesai' });
		vi.advanceTimersByTime(6999);
		expect(toasts.current?.text).toBe('Selesai');
		vi.advanceTimersByTime(1);
		expect(toasts.current).toBeUndefined();
	});

	it('gives a new message its own seven seconds', () => {
		const toasts = new Toasts();
		toasts.show({ text: 'Satu' });
		vi.advanceTimersByTime(5000);
		toasts.show({ text: 'Dua' });
		vi.advanceTimersByTime(5000);
		expect(toasts.current?.text).toBe('Dua');
		vi.advanceTimersByTime(2000);
		expect(toasts.current).toBeUndefined();
	});

	it('continues with the time that was left after a pause', () => {
		const toasts = new Toasts();
		toasts.show({ text: 'Selesai' });
		vi.advanceTimersByTime(4000);
		toasts.pause();
		vi.advanceTimersByTime(60_000);
		expect(toasts.current).toBeDefined();
		toasts.resume();
		vi.advanceTimersByTime(2999);
		expect(toasts.current).toBeDefined();
		vi.advanceTimersByTime(1);
		expect(toasts.current).toBeUndefined();
	});

	it('undoes the last action once and hides the message', async () => {
		const toasts = new Toasts();
		const first = vi.fn();
		const last = vi.fn();
		toasts.show({ text: 'Satu', undo: first });
		toasts.show({ text: 'Dua', undo: last });
		await toasts.undo();
		await toasts.undo();
		expect(first).not.toHaveBeenCalled();
		expect(last).toHaveBeenCalledOnce();
		expect(toasts.current).toBeUndefined();
	});

	it('hides the next message in time after an undo with the pointer on it', async () => {
		const toasts = new Toasts();
		toasts.show({ text: 'Satu', undo: vi.fn() });
		toasts.pause();
		await toasts.undo();
		toasts.show({ text: 'Dua' });
		vi.advanceTimersByTime(7000);
		expect(toasts.current).toBeUndefined();
	});

	it('says what went wrong when undoing fails', async () => {
		const toasts = new Toasts();
		const error = new ApiError('network');
		toasts.show({ text: 'Satu', undo: () => Promise.reject(error) });
		await toasts.undo();
		expect(toasts.current).toEqual({ text: errorText(error) });
	});
});

import type { BeforeNavigate } from '$app/navigation';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { guardUnsaved, leaveUnsaved } from './unsaved';

const callbacks = vi.hoisted(() => [] as ((navigation: BeforeNavigate) => void)[]);
vi.mock('$app/navigation', () => ({
	beforeNavigate: (callback: (navigation: BeforeNavigate) => void) => callbacks.push(callback)
}));

const destroy = vi.hoisted(() => [] as (() => void)[]);
vi.mock('svelte', async (original) => ({
	...(await original<typeof import('svelte')>()),
	onDestroy: (callback: () => void) => destroy.push(callback)
}));

const confirm = vi.fn<(text: string) => boolean>();
vi.stubGlobal('confirm', confirm);

function leave(to: string | null) {
	const cancel = vi.fn();
	const target = (path: string) => ({
		url: new URL(path, 'http://localhost'),
		route: { id: path === '/login' ? path : `/(app)${path}` }
	});
	const navigation = {
		from: target('/tasks?view=open'),
		to: to === null ? null : target(to),
		willUnload: to === null,
		cancel
	} as unknown as BeforeNavigate;
	for (const callback of callbacks) callback(navigation);
	return cancel;
}

describe('guardUnsaved', () => {
	beforeEach(() => {
		for (const callback of destroy.splice(0)) callback();
		callbacks.length = 0;
		confirm.mockReset().mockReturnValue(false);
	});

	it('does not ask without changes', () => {
		guardUnsaved(() => false);
		expect(leave('/goals')).not.toHaveBeenCalled();
		expect(confirm).not.toHaveBeenCalled();
	});

	it('stays on the page when leaving is refused', () => {
		guardUnsaved(() => true);
		expect(leave('/goals')).toHaveBeenCalled();
	});

	it('leaves when that is confirmed', () => {
		confirm.mockReturnValue(true);
		guardUnsaved(() => true);
		expect(leave('/goals')).not.toHaveBeenCalled();
	});

	it('does not ask when only the query changes, because the page stays', () => {
		guardUnsaved(() => true);
		expect(leave('/tasks?view=archived')).not.toHaveBeenCalled();
		expect(confirm).not.toHaveBeenCalled();
	});

	it('lets the browser ask when the whole page goes away', () => {
		guardUnsaved(() => true);
		expect(leave(null)).toHaveBeenCalled();
		expect(confirm).not.toHaveBeenCalled();
	});

	it('asks once for several forms, and again for the next navigation', () => {
		guardUnsaved(() => true);
		guardUnsaved(() => true);
		leave('/goals');
		expect(confirm).toHaveBeenCalledTimes(1);
		leave('/goals');
		expect(confirm).toHaveBeenCalledTimes(2);
	});

	it('does not ask inside the app about text that the menu keeps', () => {
		guardUnsaved(() => true, { keptInApp: true });
		expect(leave('/goals')).not.toHaveBeenCalled();
		expect(confirm).not.toHaveBeenCalled();
		expect(leave('/login')).toHaveBeenCalled();
		expect(leave(null)).toHaveBeenCalled();
	});

	describe('leaveUnsaved', () => {
		it('does nothing when someone wants to stay', async () => {
			const work = vi.fn();
			guardUnsaved(() => true);
			expect(await leaveUnsaved('Keluar?', work)).toBe(false);
			expect(confirm).toHaveBeenCalledExactlyOnceWith('Keluar?');
			expect(work).not.toHaveBeenCalled();
		});

		it('asks before the work, and not again for the navigation in it', async () => {
			confirm.mockReturnValue(true);
			guardUnsaved(() => true);
			let cancel = vi.fn();
			expect(await leaveUnsaved('Keluar?', () => void (cancel = leave('/login')))).toBe(true);
			expect(cancel).not.toHaveBeenCalled();
			expect(confirm).toHaveBeenCalledOnce();
		});

		it('asks again when the work failed and someone leaves later', async () => {
			confirm.mockReturnValue(true);
			guardUnsaved(() => true);
			await expect(leaveUnsaved('Keluar?', () => Promise.reject(new Error('x')))).rejects.toThrow();
			leave('/goals');
			expect(confirm).toHaveBeenCalledTimes(2);
		});

		it('does not ask without changes, or about a form that is gone', async () => {
			guardUnsaved(() => false);
			guardUnsaved(() => true);
			destroy.pop()?.();
			expect(await leaveUnsaved('Keluar?', () => undefined)).toBe(true);
			expect(confirm).not.toHaveBeenCalled();
		});
	});
});

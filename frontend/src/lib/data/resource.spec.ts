import { describe, expect, it, vi } from 'vitest';
import { Action, Resource, refreshAll, watch } from './resource.svelte';

function deferred<T>() {
	let resolve!: (value: T) => void;
	let reject!: (error: unknown) => void;
	const promise = new Promise<T>((yes, no) => {
		resolve = yes;
		reject = no;
	});
	return { promise, resolve, reject };
}

describe('Resource', () => {
	it('keeps what is on screen when loading it again fails', async () => {
		const load = vi.fn().mockResolvedValueOnce('first').mockRejectedValueOnce(new Error('down'));
		const resource = new Resource<string>(load);
		await resource.reload();
		await resource.reload();
		expect(resource.data).toBe('first');
		expect(resource.error).toEqual(new Error('down'));
	});

	it('forgets the error once loading works again', async () => {
		const load = vi.fn().mockRejectedValueOnce(new Error('down')).mockResolvedValueOnce('data');
		const resource = new Resource<string>(load);
		await resource.reload();
		await resource.reload();
		expect(resource.data).toBe('data');
		expect(resource.error).toBeUndefined();
	});

	it('ignores the answer to an older request', async () => {
		const [old, current] = [deferred<string>(), deferred<string>()];
		const load = vi.fn().mockReturnValueOnce(old.promise).mockReturnValueOnce(current.promise);
		const resource = new Resource<string>(load);
		const reloads = [resource.reload(), resource.reload()];
		current.resolve('current');
		old.resolve('old');
		await Promise.all(reloads);
		expect(resource.data).toBe('current');
	});

	it('lets an older reload wait for the newest one', async () => {
		const [old, current] = [deferred<string>(), deferred<string>()];
		const load = vi.fn().mockReturnValueOnce(old.promise).mockReturnValueOnce(current.promise);
		const resource = new Resource<string>(load);
		let done = false;
		const first = resource.reload().then(() => (done = true));
		void resource.reload();
		old.reject(new Error('aborted'));
		await new Promise((resolve) => setTimeout(resolve));
		expect(done).toBe(false);
		current.resolve('current');
		await first;
		expect(resource.data).toBe('current');
		expect(resource.error).toBeUndefined();
	});

	it('forgets data that belongs to something else', async () => {
		const resource = new Resource(
			vi.fn().mockResolvedValueOnce('a').mockRejectedValue(new Error())
		);
		await resource.reload();
		resource.clear();
		await resource.reload();
		expect(resource.data).toBeUndefined();
		expect(resource.error).toEqual(new Error());
	});

	it('cancels its request and changes nothing after it was stopped', async () => {
		const answer = deferred<string>();
		let signal: AbortSignal | undefined;
		const resource = new Resource((given) => {
			signal = given;
			return answer.promise;
		});
		const reload = resource.reload();
		resource.stop();
		answer.reject(new Error('aborted'));
		await reload;
		expect(signal?.aborted).toBe(true);
		expect(resource.error).toBeUndefined();
	});
});

describe('Action', () => {
	it('loads what is on screen again before it is done', async () => {
		const steps: string[] = [];
		const stop = watch(() => {
			steps.push('refresh');
			return Promise.resolve();
		});
		const action = new Action();
		const succeeded = await action.run(() => {
			steps.push('save');
			return Promise.resolve();
		});
		stop();
		expect({ succeeded, steps }).toEqual({ succeeded: true, steps: ['save', 'refresh'] });
		expect(action.pending).toBe(false);
	});

	it('also loads again after a failure, which may have reached the server', async () => {
		const refresh = vi.fn(() => Promise.resolve());
		const stop = watch(refresh);
		const action = new Action();
		const succeeded = await action.run(() => Promise.reject(new Error('timeout')));
		stop();
		expect(succeeded).toBe(false);
		expect(action.error).toEqual(new Error('timeout'));
		expect(refresh).toHaveBeenCalledOnce();
	});

	it('stays pending until the newest reload is on screen', async () => {
		const [old, current] = [deferred<string>(), deferred<string>()];
		const load = vi.fn().mockReturnValueOnce(old.promise).mockReturnValueOnce(current.promise);
		const resource = new Resource<string>(load);
		const stop = watch(resource.reload);
		const action = new Action();
		const saved = action.run(() => Promise.resolve());
		await vi.waitFor(() => expect(load).toHaveBeenCalledOnce());
		// A change on another device arrives.
		void refreshAll();
		old.resolve('old');
		await new Promise((resolve) => setTimeout(resolve));
		expect(action.pending).toBe(true);
		current.resolve('current');
		await saved;
		stop();
		expect(action.pending).toBe(false);
		expect(resource.data).toBe('current');
	});

	it('is free again once the work is saved, but ends with fresh data', async () => {
		const answer = deferred<void>();
		const stop = watch(() => answer.promise);
		const action = new Action();
		const saved = vi.fn();
		let ended = false;
		const run = action.run(() => Promise.resolve('result'), saved).then((ok) => (ended = ok));
		await vi.waitFor(() => expect(saved).toHaveBeenCalledWith('result'));
		expect([action.pending, ended]).toEqual([false, false]);
		answer.resolve();
		await run;
		stop();
		expect(ended).toBe(true);
	});

	it('keeps the state of a second run that starts before the first has fresh data', async () => {
		const [refresh, work] = [deferred<void>(), deferred<void>()];
		const stop = watch(() => refresh.promise);
		const action = new Action();
		const saved = vi.fn();
		const first = action.run(() => Promise.resolve(), saved);
		await vi.waitFor(() => expect(saved).toHaveBeenCalled());
		const second = action.run(() => work.promise);
		refresh.resolve();
		expect(await first).toBe(true);
		expect(action.pending).toBe(true);
		work.reject(new Error('down'));
		expect(await second).toBe(false);
		stop();
	});

	it('does not say that failed work is saved', async () => {
		const saved = vi.fn();
		await new Action().run(() => Promise.reject(new Error('down')), saved);
		expect(saved).not.toHaveBeenCalled();
	});

	it('does not start twice', async () => {
		const answer = deferred<void>();
		const action = new Action();
		const first = action.run(() => answer.promise);
		const work = vi.fn(() => Promise.resolve());
		expect(await action.run(work)).toBe(false);
		expect(work).not.toHaveBeenCalled();
		answer.resolve();
		expect(await first).toBe(true);
	});

	it('clears the error of the previous attempt', async () => {
		const action = new Action();
		await action.run(() => Promise.reject(new Error('down')));
		await action.run(() => Promise.resolve());
		expect(action.error).toBeUndefined();
	});
});

it('stops refreshing what is no longer on screen', async () => {
	const refresh = vi.fn(() => Promise.resolve());
	watch(refresh)();
	await refreshAll();
	expect(refresh).not.toHaveBeenCalled();
});

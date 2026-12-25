import { tick } from 'svelte';
import { noteSignedOut } from './session.svelte';

type Refresh = () => Promise<void>;

// Nothing on screen depends on this list, so it does not need to be reactive.
// eslint-disable-next-line svelte/prefer-svelte-reactivity
const onScreen = new Set<Refresh>();

/** Calls refresh whenever data may have changed. Returns a function that stops it. */
export function watch(refresh: Refresh): () => void {
	onScreen.add(refresh);
	return () => void onScreen.delete(refresh);
}

/** Loads everything on screen again. A resource keeps its own error, so this never fails. */
export async function refreshAll(): Promise<void> {
	await Promise.all([...onScreen].map((refresh) => refresh()));
}

/** Data from the API. It stays on screen when loading it again fails. */
export class Resource<T> {
	data = $state.raw<T>();
	error = $state.raw<unknown>();
	loading = $state(false);
	readonly #load: (signal: AbortSignal) => Promise<T>;
	#request?: AbortController;

	constructor(load: (signal: AbortSignal) => Promise<T>) {
		this.#load = load;
	}

	reload = async (): Promise<void> => {
		this.#request?.abort();
		const request = (this.#request = new AbortController());
		this.loading = true;
		try {
			const data = await this.#load(request.signal);
			if (request.signal.aborted) return;
			this.data = data;
			this.error = undefined;
		} catch (error) {
			if (request.signal.aborted) return;
			this.error = error;
			noteSignedOut(error);
		}
		this.loading = false;
	};

	stop = (): void => this.#request?.abort();
}

/** The data of a resource, for a snippet, whose parameters need a type of their own. */
export type Loaded<R extends { data?: unknown }> = NonNullable<R['data']>;

/**
 * Loads data for as long as the component exists. It loads again after a change, and when state
 * changes that `load` reads before its first await.
 */
export function useResource<T>(load: (signal: AbortSignal) => Promise<T>): Resource<T> {
	const resource = new Resource(load);
	$effect(() => watch(resource.reload));
	$effect(() => {
		void resource.reload();
		return resource.stop;
	});
	return resource;
}

/** One change at a time, for the controls that share it. */
export class Action {
	pending = $state(false);
	error = $state.raw<unknown>();

	/** Resolves to whether the work succeeded, once the screen shows the result. */
	async run(work: () => Promise<unknown>): Promise<boolean> {
		if (this.pending) return false;
		const restoreFocus = rememberFocus();
		this.pending = true;
		this.error = undefined;
		try {
			await work();
		} catch (error) {
			this.error = error;
			noteSignedOut(error);
		}
		// Also after a failure: a request that timed out may still have been carried out.
		await refreshAll();
		this.pending = false;
		await restoreFocus();
		return this.error === undefined;
	}
}

/**
 * A control loses focus when it is disabled, and when its row moves to another list. Keyboard
 * and screen reader users would then start at the top of the page again.
 */
function rememberFocus(): () => Promise<void> {
	if (typeof document === 'undefined') return () => Promise.resolve();
	const control = document.activeElement;
	const heading = control?.closest('section')?.querySelector<HTMLElement>('h2');
	return async () => {
		await tick();
		if (!(control instanceof HTMLElement) || document.activeElement !== document.body) return;
		if (control !== document.body) control.focus({ preventScroll: true });
		if (document.activeElement !== document.body) return;
		const target = heading?.isConnected ? heading : document.getElementById('content');
		target?.setAttribute('tabindex', '-1');
		target?.focus({ preventScroll: true });
	};
}

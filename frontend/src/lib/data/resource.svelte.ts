import { rememberFocus } from './focus';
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
	#newest?: Promise<void>;

	constructor(load: (signal: AbortSignal) => Promise<T>) {
		this.#load = load;
	}

	/** Resolves once the newest data is there, also when another reload took over meanwhile. */
	reload = (): Promise<void> => {
		this.#request?.abort();
		this.#request = new AbortController();
		return (this.#newest = this.#run(this.#request.signal));
	};

	async #run(signal: AbortSignal): Promise<void> {
		this.loading = true;
		try {
			const data = await this.#load(signal);
			if (signal.aborted) return this.#newest;
			this.data = data;
			this.error = undefined;
		} catch (error) {
			if (signal.aborted) return this.#newest;
			this.error = error;
			noteSignedOut(error);
		}
		this.loading = false;
	}

	/** Resolves when nothing is loading any more. */
	settled = (): Promise<void> => this.#newest ?? Promise.resolve();

	/** Forgets what is on screen, for example because the next data is about something else. */
	clear = (): void => {
		this.data = undefined;
		this.error = undefined;
	};

	stop = (): void => {
		this.#request?.abort();
		this.#newest = undefined;
	};
}

/** The data of a resource, for a snippet, whose parameters need a type of their own. */
export type Loaded<R extends { data?: unknown }> = NonNullable<R['data']>;

/**
 * Loads data for as long as the component exists. It loads again after a change, and when state
 * changes that `load` reads before its first await. Data of another `key`, such as the id in the
 * address, does not stay on screen meanwhile.
 */
export function useResource<T>(
	load: (signal: AbortSignal) => Promise<T>,
	key?: () => string
): Resource<T> {
	const resource = new Resource(load);
	let shown: string | undefined;
	$effect(() => watch(resource.reload));
	$effect(() => {
		const wanted = key?.();
		if (wanted !== shown) resource.clear();
		shown = wanted;
		void resource.reload();
		return resource.stop;
	});
	return resource;
}

/** One change at a time, for the controls that share it. */
export class Action {
	pending = $state(false);
	error = $state.raw<unknown>();

	/**
	 * Resolves to whether the work succeeded, once the screen shows the result. That can take a
	 * while, so `saved` is called as soon as the work is done, and the controls are free from then on.
	 */
	async run<Result>(
		work: () => Promise<Result>,
		saved?: (result: Result) => void
	): Promise<boolean> {
		if (this.pending) return false;
		const restoreFocus = rememberFocus();
		this.pending = true;
		this.error = undefined;
		let succeeded = false;
		let freed = false;
		try {
			const result = await work();
			succeeded = true;
			if (saved) {
				freed = true;
				this.pending = false;
				saved(result);
			}
		} catch (error) {
			this.error = error;
			noteSignedOut(error);
		}
		// Also after a failure: a request that timed out may still have been carried out.
		await refreshAll();
		// By now another run may have taken over the controls.
		if (!freed) this.pending = false;
		await restoreFocus();
		return succeeded;
	}
}

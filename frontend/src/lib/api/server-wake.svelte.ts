/** The free hosting lets the server sleep after 15 minutes without a request. */
const ASLEEP_AFTER_MS = 14 * 60_000;
/** A request to a sleeping server may be held until it is up, which takes about a minute. */
const PROBE_TIMEOUT_MS = 20_000;
/** A server that is awake answers well before this, so nothing is shown for it. */
const QUIET_MS = 3_000;
const PAUSE_MS = 3_000;
const GIVE_UP_MS = 3 * 60_000;
/** One question and one pause take less than this, unless the phone froze the page. */
const FROZEN_MS = 2 * (PROBE_TIMEOUT_MS + PAUSE_MS);

/** `woken` means the answer had to be waited for, `starting` that it never came. */
export type Woke = 'awake' | 'woken' | 'starting' | 'unreachable';

export class ServerWake {
	/** True while the app waits for the server, for the message on screen. */
	waking = $state(false);
	#answeredAt?: number;
	#wokenAt = 0;
	#running?: Promise<Woke>;
	readonly #fetchFn: typeof fetch;

	constructor(fetchFn: typeof fetch = (input, init) => fetch(input, init)) {
		this.#fetchFn = fetchFn;
	}

	answered(): void {
		this.#answeredAt = Date.now();
	}

	mayBeAsleep(): boolean {
		if (this.waking) return true;
		return this.#answeredAt !== undefined && Date.now() - this.#answeredAt >= ASLEEP_AFTER_MS;
	}

	wokenSince(time: number): boolean {
		return this.#wokenAt >= time;
	}

	/**
	 * Resolves once the server answers. Everybody who waits shares the same questions to it.
	 * With a signal that aborts, the caller stops waiting and the others do not.
	 */
	wait(signal?: AbortSignal): Promise<Woke> {
		this.#running ??= this.#poll().finally(() => (this.#running = undefined));
		if (!signal) return this.#running;
		const running = this.#running;
		return new Promise((resolve) => {
			const stop = () => resolve('starting');
			if (signal.aborted) return stop();
			signal.addEventListener('abort', stop, { once: true });
			void running.then(resolve).finally(() => signal.removeEventListener('abort', stop));
		});
	}

	async #poll(): Promise<Woke> {
		let started = Date.now();
		let asked = started;
		let slow = false;
		const show = () => {
			slow = true;
			this.waking = true;
		};
		const quiet = setTimeout(show, QUIET_MS);
		try {
			for (;;) {
				const state = await this.#probe();
				if (state === 'unreachable') return 'unreachable';
				if (state === 'answered') {
					this.answered();
					if (!slow) return 'awake';
					this.#wokenAt = Date.now();
					return 'woken';
				}
				show();
				// Time asleep in a pocket is not time spent waiting.
				const now = Date.now();
				if (now - asked >= FROZEN_MS) started = now;
				asked = now;
				if (now - started >= GIVE_UP_MS) return 'starting';
				await new Promise((resolve) => setTimeout(resolve, PAUSE_MS));
			}
		} finally {
			clearTimeout(quiet);
			this.waking = false;
		}
	}

	/** Asks the one address that does not touch the database. */
	async #probe(): Promise<'answered' | 'starting' | 'unreachable'> {
		const timeout = new AbortController();
		const timer = setTimeout(() => timeout.abort(), PROBE_TIMEOUT_MS);
		try {
			const response = await this.#fetchFn('/api/live', {
				signal: timeout.signal,
				cache: 'no-store'
			});
			if (response.status !== 503) return 'answered';
			const body = (await response.json().catch(() => undefined)) as
				{ error?: unknown } | undefined;
			return body?.error === 'server_starting' ? 'starting' : 'answered';
		} catch {
			return timeout.signal.aborted ? 'starting' : 'unreachable';
		} finally {
			clearTimeout(timer);
		}
	}
}

/** The one of this app. */
export const serverWake = new ServerWake();

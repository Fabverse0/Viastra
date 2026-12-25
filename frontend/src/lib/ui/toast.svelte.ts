import { session } from '#lib/data/session.svelte.js';
import { errorText } from '#lib/errors.js';

const VISIBLE_MS = 7000;

export type ToastMessage = {
	text: string;
	/** Puts back what was done. The message offers to undo only when this is given. */
	undo?: () => unknown;
};

/** One short message at a time. A new one takes the place of the last. */
export class Toasts {
	current = $state.raw<ToastMessage>();
	#timer?: ReturnType<typeof setTimeout>;
	#started = 0;
	#left = VISIBLE_MS;
	#paused = false;

	show = (message: ToastMessage): void => {
		if (session.accountChanged) return;
		this.current = message;
		this.#left = VISIBLE_MS;
		if (this.#paused) clearTimeout(this.#timer);
		else this.#start();
	};

	hide = (): void => {
		clearTimeout(this.#timer);
		this.#paused = false;
		this.current = undefined;
	};

	/** While someone points at the message or has it focused, it stays. */
	pause = (): void => {
		if (this.#paused || !this.current) return;
		this.#paused = true;
		clearTimeout(this.#timer);
		this.#left -= Date.now() - this.#started;
	};

	resume = (): void => {
		if (!this.#paused) return;
		this.#paused = false;
		if (this.current) this.#start();
	};

	/** Undoes the last action once. Says so when that fails. */
	undo = async (): Promise<void> => {
		const undo = this.current?.undo;
		if (!undo) return;
		this.hide();
		try {
			await undo();
		} catch (error) {
			this.show({ text: errorText(error) });
		}
	};

	#start() {
		clearTimeout(this.#timer);
		this.#started = Date.now();
		this.#timer = setTimeout(this.hide, this.#left);
	}
}

export const toast = new Toasts();

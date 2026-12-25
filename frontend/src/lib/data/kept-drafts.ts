import type { DraftStore, Kept } from './draft.svelte';

const PREFIX = 'viastra.draft.';
/** Goes up when someone signs out, so that forms that are still open write nothing any more. */
let signedOut = 0;

/** Keeps a draft in this browser, for one user and one thing, such as the log of a day. */
export function draftStore(userId: string, name: string): DraftStore {
	const key = `${PREFIX}${userId}.${name}`;
	const since = signedOut;
	return {
		read: () => {
			try {
				return parse(localStorage.getItem(key));
			} catch {
				return undefined;
			}
		},
		write: (kept) => {
			if (since !== signedOut) return;
			try {
				if (kept) localStorage.setItem(key, JSON.stringify(kept));
				else localStorage.removeItem(key);
			} catch {
				// The storage is full or blocked. The text is still on screen.
			}
		}
	};
}

/** Removes all drafts of a user from this browser. Call it when that user has signed out. */
export function forgetDrafts(userId: string): void {
	signedOut++;
	try {
		const keys = Array.from({ length: localStorage.length }, (_, index) => localStorage.key(index));
		for (const key of keys) {
			if (key?.startsWith(`${PREFIX}${userId}.`)) localStorage.removeItem(key);
		}
	} catch {
		// Without storage there is nothing to remove.
	}
}

function parse(text: string | null): Kept | undefined {
	const kept = text === null ? null : (JSON.parse(text) as Partial<Kept> | null);
	const isRecord = (value: unknown) => typeof value === 'object' && value !== null;
	return isRecord(kept?.fields) && isRecord(kept?.over) ? (kept as Kept) : undefined;
}

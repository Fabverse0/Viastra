import type { DraftStore, Kept } from './draft.svelte';

const PREFIX = 'viastra.draft.';
const signOutKey = (userId: string) => `${PREFIX}signout.${userId}`;
const localSignOuts = new Map<string, string>();

/** Keeps a draft in this browser, for one user and one thing, such as the log of a day. */
export function draftStore(userId: string, name: string): DraftStore {
	const key = `${PREFIX}${userId}.${name}`;
	const marker = signOutKey(userId);
	const local = localSignOuts.get(userId);
	const since = readSignOut(marker);
	return {
		read: () => {
			try {
				return parse(localStorage.getItem(key));
			} catch {
				return undefined;
			}
		},
		write: (kept) => {
			if (local !== localSignOuts.get(userId)) return;
			try {
				if (since !== localStorage.getItem(marker)) return;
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
	const marker = signOutKey(userId);
	const stamp = crypto.getRandomValues(new Uint32Array(4)).join('-');
	localSignOuts.set(userId, stamp);
	try {
		try {
			localStorage.setItem(marker, stamp);
		} catch {
			// Try again after freeing the draft storage.
		}
		const keys = Array.from({ length: localStorage.length }, (_, index) => localStorage.key(index));
		for (const key of keys) {
			if (key?.startsWith(`${PREFIX}${userId}.`)) localStorage.removeItem(key);
		}
		if (localStorage.getItem(marker) !== stamp) localStorage.setItem(marker, stamp);
	} catch {
		// Browser storage may be blocked.
	}
}

function readSignOut(marker: string): string | null {
	try {
		return localStorage.getItem(marker);
	} catch {
		return null;
	}
}

function parse(text: string | null): Kept | undefined {
	const kept = text === null ? null : (JSON.parse(text) as Partial<Kept> | null);
	const isRecord = (value: unknown) => typeof value === 'object' && value !== null;
	return isRecord(kept?.fields) && isRecord(kept?.over) ? (kept as Kept) : undefined;
}

type Store = Pick<Storage, 'length' | 'key' | 'removeItem'>;

const PREFIX = 'viastra-personal:';

/**
 * The key for anything in localStorage or sessionStorage that belongs to a person, such as a draft.
 * Signing out removes everything under these keys, also when the code that wrote it is not loaded.
 */
export function personalKey(userId: string, name: string): string {
	return `${PREFIX}${userId}:${name}`;
}

/** Leaves nothing behind of whoever used this browser. */
export function clearPersonal(stores?: Store[]): void {
	try {
		for (const store of stores ?? [localStorage, sessionStorage]) {
			const keys = Array.from({ length: store.length }, (_, index) => store.key(index));
			for (const key of keys) if (key?.startsWith(PREFIX)) store.removeItem(key);
		}
	} catch {
		// Without access to storage nothing was written to it either.
	}
}

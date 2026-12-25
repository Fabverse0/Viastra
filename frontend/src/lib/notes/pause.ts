/** Waits for typing to stop. A newer search aborts this one before it sends anything. */
export async function typingPause(signal: AbortSignal) {
	await new Promise((resolve) => setTimeout(resolve, 220));
	signal.throwIfAborted();
}

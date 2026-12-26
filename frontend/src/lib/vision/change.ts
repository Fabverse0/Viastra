import {
	listVisionItems,
	patchVisionItem,
	patchWish,
	reorderVisionItems,
	type VisionItem,
	type Wish
} from '#lib/api/manifesting.js';
import { refreshAll, type Action } from '#lib/data/resource.svelte.js';
import { m } from '#lib/paraglide/messages.js';
import { toast } from '#lib/ui/toast.svelte.js';
import { fulfilledDay } from './describe';

/**
 * Marks a wish as fulfilled, with a message to undo it. Taking that back asks first, because the
 * date cannot be restored.
 */
export async function fulfil(
	action: Action,
	{ id, title, fulfilledAt }: Wish,
	fulfilled: boolean,
	accept: (answer: Wish) => void,
	timeZone: string
) {
	if (!fulfilled && fulfilledAt !== null) {
		const date = fulfilledDay(fulfilledAt, timeZone);
		if (!confirm(m.wish_unfulfil_confirm({ date }))) return;
	}
	const done = await action.run(async () => accept(await patchWish(id, { fulfilled })));
	if (!done || !fulfilled) return;
	toast.show({
		text: m.wish_fulfilled_toast({ title }),
		undo: async () => {
			await patchWish(id, { fulfilled: false });
			await refreshAll();
		}
	});
}

/** Puts a wish in the archive, with a message to undo it. */
export async function archiveWish(
	action: Action,
	{ id, title }: Wish,
	accept: (answer: Wish) => void
): Promise<boolean> {
	const done = await action.run(async () => accept(await patchWish(id, { archived: true })));
	if (!done) return false;
	toast.show({
		text: m.vision_put_away({ title }),
		undo: async () => {
			await patchWish(id, { archived: false });
			await refreshAll();
		}
	});
	return true;
}

/** Puts a vision item in the archive, with a message that also brings back its place. */
export async function archiveVisionItem(
	action: Action,
	{ id, title }: VisionItem,
	accept: (answer: VisionItem) => void
): Promise<boolean> {
	let order: string[] | undefined;
	const done = await action.run(async () => {
		// The backend puts a restored item last. Without the order it can still be archived.
		const board = await listVisionItems().catch(() => undefined);
		order = board?.items.map((item) => item.id);
		accept(await patchVisionItem(id, { archived: true }));
	});
	if (!done) return false;
	toast.show({
		text: m.vision_put_away({ title }),
		undo: async () => {
			await patchVisionItem(id, { archived: false });
			// The board may have changed meanwhile. The item is back then, only at the end.
			if (order) await reorderVisionItems(order).catch(() => undefined);
			await refreshAll();
		}
	});
	return true;
}

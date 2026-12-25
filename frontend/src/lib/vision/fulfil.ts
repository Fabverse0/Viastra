import { patchWish, type Wish } from '#lib/api/manifesting.js';
import { refreshAll, type Action } from '#lib/data/resource.svelte.js';
import { m } from '#lib/paraglide/messages.js';
import { toast } from '#lib/ui/toast.svelte.js';

/** Marks a wish as fulfilled, with a message to undo it, or takes that back. */
export async function fulfil(
	action: Action,
	{ id, title }: Wish,
	fulfilled: boolean,
	accept: (answer: Wish) => void
) {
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

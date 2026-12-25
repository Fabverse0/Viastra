import { ApiError } from '#lib/api/client.js';
import { errorText } from '#lib/errors.js';
import { m } from '#lib/paraglide/messages.js';

const byCode: Record<string, () => string> = {
	reward_locked: m.wish_error_locked,
	already_promoted: m.wish_error_promoted,
	item_fulfilled: m.wish_error_fulfilled,
	item_archived: m.wish_error_archived,
	goal_archived: m.wish_error_goal_archived,
	goal_cancelled: m.wish_error_goal_cancelled,
	invalid_estimated_price: m.wish_error_price,
	invalid_url: m.vision_error_address,
	invalid_image_url: m.vision_error_address,
	invalid_content: m.affirmation_error_content
};

/** The shared text says something about the Inbox for some of these codes. */
export function visionErrorText(error: unknown): string {
	const known = error instanceof ApiError ? byCode[error.code ?? ''] : undefined;
	return (known ?? (() => errorText(error)))();
}

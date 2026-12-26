import type { PatchReviewInput, Review } from '#lib/api/reviews.js';

export type ReviewForm = { content: string; nextFocus: string };
type Stored = Pick<Review, 'content' | 'nextFocus'>;

/** The backend counts the text in bytes. */
export const MAX_CONTENT_BYTES = 200 * 1024;
export const MAX_FOCUS = 200;

export function reviewForm({ content, nextFocus }: Stored): ReviewForm {
	return { content, nextFocus };
}

export function reviewChanges(stored: Stored, form: ReviewForm): PatchReviewInput {
	const changes: PatchReviewInput = {};
	if (form.content !== stored.content) changes.content = form.content;
	const nextFocus = form.nextFocus.trim();
	if (nextFocus !== stored.nextFocus) changes.nextFocus = nextFocus;
	return changes;
}

/**
 * Turns pasted lines into one, and leaves the space that someone is typing. The backend refuses
 * control characters, which nobody can see.
 */
export function oneLine(text: string): string {
	return text.replace(/[\p{Cc}\u2028\u2029]+/gu, ' ');
}

export type ReviewState = 'empty' | 'started' | 'done';

export function reviewState(review: Stored & Pick<Review, 'completedAt'>): ReviewState {
	if (review.completedAt !== null) return 'done';
	return review.content.trim() || review.nextFocus.trim() ? 'started' : 'empty';
}

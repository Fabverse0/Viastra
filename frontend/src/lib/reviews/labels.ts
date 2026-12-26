import type { ReviewKind } from '#lib/api/reviews.js';
import { m } from '#lib/paraglide/messages.js';
import type { ReviewState } from './form';

export const kindLabels: Record<ReviewKind, () => string> = {
	weekly: m.review_weekly,
	monthly: m.review_monthly,
	yearly: m.review_yearly
};

export const stateLabels: Record<ReviewState, () => string> = {
	empty: m.review_state_empty,
	started: m.review_state_started,
	done: m.review_state_done
};

/** How the periods around today are called, and the focus that belongs to them. */
export const periodLabels = {
	weekly: {
		current: m.review_this_week,
		previous: m.review_last_week,
		focus: m.review_focus_week,
		nextFocus: m.review_next_week,
		prompts: [m.review_prompt_week_1, m.review_prompt_week_2, m.review_prompt_week_3]
	},
	monthly: {
		current: m.review_this_month,
		previous: m.review_last_month,
		focus: m.review_focus_month,
		nextFocus: m.review_next_month,
		prompts: [m.review_prompt_month_1, m.review_prompt_month_2, m.review_prompt_month_3]
	},
	yearly: {
		current: m.review_this_year,
		previous: m.review_last_year,
		focus: m.review_focus_year,
		nextFocus: m.review_next_year,
		prompts: [m.review_prompt_year_1, m.review_prompt_year_2, m.review_prompt_year_3]
	}
} satisfies Record<ReviewKind, unknown>;

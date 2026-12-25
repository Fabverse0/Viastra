import type { Mood } from '#lib/api/dailylog.js';
import { m } from '#lib/paraglide/messages.js';

export const moods: { value: Mood; label: () => string }[] = [
	{ value: 1, label: m.mood_1 },
	{ value: 2, label: m.mood_2 },
	{ value: 3, label: m.mood_3 },
	{ value: 4, label: m.mood_4 },
	{ value: 5, label: m.mood_5 }
];

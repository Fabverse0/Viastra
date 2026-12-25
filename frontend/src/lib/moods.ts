import type { Mood } from '#lib/api/dailylog.js';
import { m } from '#lib/paraglide/messages.js';

export const moods: { value: Mood; emoji: string; label: () => string }[] = [
	{ value: 1, emoji: '😞', label: m.mood_1 },
	{ value: 2, emoji: '😕', label: m.mood_2 },
	{ value: 3, emoji: '😐', label: m.mood_3 },
	{ value: 4, emoji: '🙂', label: m.mood_4 },
	{ value: 5, emoji: '😄', label: m.mood_5 }
];

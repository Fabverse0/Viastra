export type SkyPeriod = 'morning' | 'day' | 'night';

/** The hour is the user's local time, 0 to 23. A new day starts at 03:00. */
export function skyPeriod(hour: number): SkyPeriod {
	if (hour >= 3 && hour < 11) return 'morning';
	if (hour >= 11 && hour < 18) return 'day';
	return 'night';
}

import type { AreaColor, AreaIcon } from '#lib/api/areas.js';
import type { DataImportProblem, DataTable } from '#lib/api/data-import.js';
import type { PushDevice } from '#lib/api/push.js';
import { ApiError } from '#lib/api/client.js';
import { errorText } from '#lib/errors.js';
import { m } from '#lib/paraglide/messages.js';

export const colours: Record<AreaColor, () => string> = {
	gray: m.area_gray,
	red: m.area_red,
	orange: m.area_orange,
	yellow: m.area_yellow,
	green: m.area_green,
	teal: m.area_teal,
	blue: m.area_blue,
	purple: m.area_purple,
	pink: m.area_pink
};
export const icons: Record<AreaIcon, () => string> = {
	'graduation-cap': m.area_cap,
	briefcase: m.area_bag,
	'heart-pulse': m.area_heart,
	wallet: m.area_wallet,
	users: m.area_users,
	palette: m.area_palette,
	handshake: m.area_handshake,
	circle: m.area_circle
};
export const tables: Record<DataTable, () => string> = {
	areas: m.data_areas,
	goals: m.data_goals,
	milestones: m.data_milestones,
	goalProgressEntries: m.data_entries,
	achievements: m.data_achievements,
	affirmations: m.data_affirmations,
	visionItems: m.data_vision,
	wishlistItems: m.data_wishlist,
	tasks: m.data_tasks,
	taskOccurrences: m.data_occurrences,
	calendarEvents: m.data_events,
	calendarEventOccurrences: m.data_event_occurrences,
	dailyFocus: m.data_focus,
	notes: m.data_notes,
	inboxItems: m.data_inbox,
	dailyLogs: m.data_logs,
	reviews: m.data_reviews,
	githubRepos: m.data_repos,
	githubCommitDays: m.data_commit_days,
	codingDays: m.data_coding_days,
	codingTimes: m.data_coding_times,
	timelineEvents: m.data_timeline
};

const errors: Record<string, () => string> = {
	area_has_open_goals: m.area_in_use,
	name_taken: m.area_taken,
	invalid_name: m.area_invalid,
	invalid_time_zone: m.settings_zone_invalid,
	invalid_quiet_hours: m.reminder_same,
	too_many_devices: m.push_limit,
	too_many_tests: m.push_wait,
	push_unavailable: m.push_unavailable,
	invalid_file: m.data_invalid,
	unsupported_format: m.data_invalid,
	account_not_empty: m.data_full,
	file_too_large: m.data_large,
	import_timeout: m.data_timeout,
	upload_failed: m.data_busy,
	server_busy: m.data_busy,
	import_in_progress: m.data_busy,
	export_in_progress: m.data_busy,
	invalid_data: m.data_problems
};

export function settingsError(error: unknown) {
	if (error instanceof ApiError && error.code && Object.hasOwn(errors, error.code))
		return errors[error.code]();
	return errorText(error);
}

export function issueText({ table, row, field, code }: DataImportProblem) {
	const category =
		table && Object.hasOwn(tables, table)
			? tables[table as DataTable]()
			: table === 'profile'
				? m.data_profile()
				: table === 'notificationSettings'
					? m.reminder_title()
					: table;
	const location = [category, row ? m.data_row({ row }) : '', field].filter(Boolean).join(', ');
	let reason: string = m.data_value();
	if (code.startsWith('duplicate_')) reason = m.data_duplicate();
	else if (code.startsWith('missing_') || code === 'null_value') reason = m.data_missing();
	else if (code === 'unknown_reference') reason = m.data_reference();
	else if (code.startsWith('unknown_')) reason = m.data_unknown();
	else if (code === 'too_many_links') reason = m.data_links();
	else if (Object.hasOwn(errors, code)) reason = errors[code]();
	return [location, reason].filter(Boolean).join('. ');
}

export function deviceName(device: PushDevice) {
	const browsers = {
		chrome: 'Chrome',
		edge: 'Edge',
		firefox: 'Firefox',
		opera: 'Opera',
		safari: 'Safari',
		samsung: 'Samsung Internet',
		other: m.push_other_browser()
	};
	const platforms = {
		android: 'Android',
		chromeos: 'ChromeOS',
		ios: 'iOS',
		linux: 'Linux',
		macos: 'macOS',
		windows: 'Windows',
		other: m.push_other_system()
	};
	return m.push_device({ browser: browsers[device.browser], platform: platforms[device.platform] });
}

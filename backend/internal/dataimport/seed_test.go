package dataimport

import (
	"fmt"
	"regexp"
	"strconv"
	"testing"
)

// id returns a fixed UUIDv7. Its time differs for every number, as in real data.
func id(n int) string { return fmt.Sprintf("019b%04d-0000-7000-8000-%012d", n, n) }

var seedID = regexp.MustCompile(`#(\d+)`)

// seed gives the user rows in every table, archived ones included, that keep to all
// rules of the modules. #12 stands for id(12), and AT for an instant.
func (a account) seed(t *testing.T) {
	t.Helper()
	for _, statement := range []string{
		`UPDATE users SET time_zone = 'Asia/Tokyo', locale = 'en' WHERE id = $1`,
		`INSERT INTO notification_settings (user_id, quiet_start, quiet_end, check_in_time, morning_summary_time, telegram_enabled, web_push_enabled, created_at, updated_at)
			VALUES ($1, '22:00', '06:00', '21:15', '07:05', true, false, 'AT', 'AT')`,
		`INSERT INTO areas (id, user_id, name, color, icon, position, created_at, updated_at, archived_at) VALUES
			('#101', $1, 'Kesehatan', 'green', 'heart-pulse', 1, 'AT', 'AT', NULL),
			('#102', $1, 'Old area', 'gray', 'circle', 2, 'AT', 'AT', 'AT'),
			('#103', $1, 'kesehatan', 'pink', 'users', 3, 'AT', 'AT', 'AT')`,
		`INSERT INTO goals (id, user_id, area_id, title, description, start_date, end_date, status, progress_type, manual_progress,
				target_value, unit, completed_at, created_at, updated_at, archived_at) VALUES
			('#201', $1, '#101', 'Lari 500 km', 'Pelan, lihat [[note:#601|ide]].', '2026-01-01', '2026-12-31', 'active', 'target', 0, 500, 'km', NULL, 'AT', 'AT', NULL),
			('#202', $1, '#102', 'Old goal', '', '2026-01-01', '2026-12-31', 'completed', 'auto', 0, NULL, '', 'AT', 'AT', 'AT', 'AT'),
			('#203', $1, '#101', 'Baca buku', '', '2026-01-01', '2026-12-31', 'paused', 'manual', 35, NULL, '', NULL, 'AT', 'AT', NULL),
			('#204', $1, '#101', 'Tidur cukup', '', '2026-01-01', '2026-12-31', 'completed', 'auto', 0, NULL, '', 'AT', 'AT', 'AT', NULL),
			('#205', $1, '#102', 'Batal', '', '2026-01-01', '2026-12-31', 'cancelled', 'target', 0, 12.50, 'jam', NULL, 'AT', 'AT', NULL),
			('#206', $1, '#102', 'Forgotten', '', '2026-01-01', '2026-12-31', 'active', 'auto', 0, NULL, '', NULL, 'AT', 'AT', 'AT')`,
		`INSERT INTO milestones (id, user_id, goal_id, title, due_date, position, celebrate, completed_at, created_at, updated_at, archived_at) VALUES
			('#301', $1, '#201', 'First 100 km', '2027-03-31', 1, true, 'AT', 'AT', 'AT', NULL),
			('#302', $1, '#201', 'Dropped', NULL, 2, false, NULL, 'AT', 'AT', 'AT'),
			('#303', $1, '#204', 'Seminggu', NULL, 1, false, 'AT', 'AT', 'AT', NULL),
			('#304', $1, '#204', 'Sebulan', NULL, 2, true, NULL, 'AT', 'AT', NULL)`,
		`INSERT INTO goal_progress_entries (id, user_id, goal_id, value, note, entry_date, created_at, updated_at, archived_at) VALUES
			('#401', $1, '#201', 12.50, E'Pagi\n\nHujan [[goal:#203]]', '2026-12-05', 'AT', 'AT', NULL),
			('#402', $1, '#201', 999999999999.99, '', '2026-12-06', 'AT', 'AT', 'AT'),
			('#403', $1, '#201', 100, '', '2026-12-24', 'AT', 'AT', NULL)`,
		`INSERT INTO achievements (id, user_id, source, goal_id, milestone_id, area_id, title, description, achieved_on, evidence, in_cv, in_portfolio,
				linkedin_posted_on, title_edited, area_edited, date_edited, withdrawn_at, created_at, updated_at, archived_at) VALUES
			('#501', $1, 'auto', '#201', '#301', NULL, '100 km pertama', '', '2026-12-20', '[]', false, false, NULL, true, true, true, NULL, 'AT', 'AT', NULL),
			('#502', $1, 'manual', NULL, NULL, '#101', 'Juara lomba', 'Untuk [[goal:#201]].', '2026-12-19',
				'[{"label": "Foto [asli]", "url": "https://example.com/a?b=<c>&copy;=1"}]', true, true, '2026-12-20', false, false, false, NULL, 'AT', 'AT', NULL),
			('#503', $1, 'auto', '#201', NULL, '#101', 'Lari 500 km', '', '2026-12-18', '[]', false, false, NULL, false, false, false, 'AT', 'AT', 'AT', NULL),
			('#504', $1, 'auto', '#202', NULL, '#102', 'Old goal', '', '2026-12-20', '[]', false, false, NULL, false, false, false, NULL, 'AT', 'AT', 'AT'),
			('#505', $1, 'auto', '#204', NULL, '#101', 'Tidur cukup', '', '2026-12-20', '[]', false, false, NULL, false, false, false, NULL, 'AT', 'AT', NULL)`,
		`INSERT INTO affirmations (id, user_id, content, last_shown_at, created_at, updated_at, archived_at) VALUES
			('#551', $1, E'Aku tenang.\n\nAku *cukup* [[goal:#201]].', '2026-12-21 05:00:00+00', 'AT', 'AT', NULL),
			('#552', $1, 'Old affirmation', NULL, 'AT', 'AT', 'AT'),
			('#553', $1, 'Aku berani', '2026-12-22 05:00:00+00', 'AT', 'AT', NULL)`,
		`INSERT INTO vision_items (id, user_id, area_id, title, description, image_url, position, created_at, updated_at, archived_at) VALUES
			('#561', $1, '#101', 'Rumah [impian]', 'Dekat *laut*, [[wishlist_item:#571]].', 'https://example.com/a.jpg?w=1&copy=2', 1, 'AT', 'AT', NULL),
			('#562', $1, NULL, 'Old vision', '', NULL, 1, 'AT', 'AT', 'AT')`,
		`INSERT INTO wishlist_items (id, user_id, title, description, url, estimated_price, reward_goal_id, promoted_goal_id, fulfilled_at, created_at, updated_at, archived_at) VALUES
			('#571', $1, 'Jam lari', 'Dari [[milestone:#301]].', 'https://example.com/jam?a=1&b=2', 1500000.90, '#202', '#201', 'AT', 'AT', 'AT', NULL),
			('#572', $1, 'Old wish', '', NULL, NULL, NULL, NULL, NULL, 'AT', 'AT', 'AT')`,
		`INSERT INTO tasks (id, user_id, area_id, milestone_id, title, notes, due_date, recurrence_rule, recurrence_start, completed_at, created_at, updated_at, archived_at) VALUES
			('#701', $1, NULL, '#301', 'Beli sepatu', 'Ukuran 42, [[wishlist_item:#571|jam]]', '2027-01-10', NULL, NULL, NULL, 'AT', 'AT', NULL),
			('#702', $1, '#101', NULL, 'Peregangan', '', NULL, 'FREQ=DAILY', '2026-12-01', NULL, 'AT', 'AT', NULL),
			('#703', $1, NULL, NULL, 'Daftar lomba', '', '2026-12-20', NULL, NULL, 'AT', 'AT', 'AT', NULL),
			('#704', $1, NULL, NULL, 'Old task', '', NULL, NULL, NULL, NULL, 'AT', 'AT', 'AT')`,
		`UPDATE tasks SET planned_date = '2027-01-09', planned_start = '23:00', planned_end = '01:30' WHERE user_id = $1 AND id = '#701'`,
		`INSERT INTO calendar_events (id, user_id, area_id, title, notes, starts_at, ends_at, start_date, end_date, created_at, updated_at, archived_at) VALUES
			('#681', $1, '#101', 'Rapat', 'Bawa [[task:#702]]', '2027-01-07 08:00:00+00', '2027-01-07 09:00:00+00', NULL, NULL, 'AT', 'AT', NULL),
			('#682', $1, NULL, 'Kemah', '', NULL, NULL, '2027-01-08', '2027-01-10', 'AT', 'AT', 'AT')`,
		`INSERT INTO calendar_events (id, user_id, title, start_date, end_date, start_time, end_time, recurrence_rule, created_at, updated_at) VALUES
			('#683', $1, 'Kuliah', '2027-01-07', '2027-01-07', '08:00', '09:40', 'FREQ=WEEKLY;BYDAY=TH', 'AT', 'AT')`,
		`INSERT INTO calendar_event_occurrences (event_id, user_id, occurrence_date, cancelled, start_date, end_date, start_time, end_time, created_at, updated_at) VALUES
			('#683', $1, '2027-01-14', false, '2027-01-15', '2027-01-15', '10:00', '11:40', 'AT', 'AT'),
			('#683', $1, '2027-01-21', true, NULL, NULL, NULL, NULL, 'AT', 'AT')`,
		`INSERT INTO task_occurrences (task_id, user_id, occurrence_date, status, completed_at, created_at, updated_at) VALUES
			('#702', $1, '2026-12-19', 'done', 'AT', 'AT', 'AT'),
			('#702', $1, '2026-12-20', 'done', 'AT', 'AT', 'AT'),
			('#702', $1, '2026-12-21', 'skipped', NULL, 'AT', 'AT'),
			('#702', $1, '2026-12-22', 'open', NULL, 'AT', 'AT')`,
		`UPDATE task_occurrences SET planned_date = '2026-12-22', planned_start = '06:00', planned_end = '07:30' WHERE user_id = $1 AND occurrence_date = '2026-12-22'`,
		`INSERT INTO daily_focus (user_id, focus_date, position, task_id, created_at) VALUES
			($1, '2026-12-24', 1, '#701', 'AT'), ($1, '2026-12-24', 2, '#702', 'AT'), ($1, '2026-12-24', 3, '#703', 'AT'), ($1, '2026-12-20', 1, '#703', 'AT')`,
		`INSERT INTO notes (id, user_id, title, body, frontmatter, created_at, updated_at, archived_at) VALUES
			('#601', $1, 'Ide', E'# Ide\r\n\nTautan [[goal:#201|lari]], [[review:#801]], [[daily_log:#751]] dan [[task:#702]]. Dua kali [[goal:#201]].',
				'{"tags": ["work", "true"], "rating": 1.50, "big": 12345678901234567890, "draft": null, "related": ["[[goal:#201|lari \\u00e9]]"]}', 'AT', 'AT', NULL),
			('#602', $1, 'Old note', 'Ke [[achievement:#502]] dan [[vision_item:#561]].', '{}', 'AT', 'AT', 'AT'),
			('#603', $1, 'Same', '', '{}', 'AT', 'AT', NULL), ('#604', $1, 'Same', '', '{}', 'AT', 'AT', NULL)`,
		`INSERT INTO notes (id, user_id, title, body, frontmatter, created_at, updated_at) VALUES
			('#605', $1, 'Rencana 🏃🏽‍♀️ é', repeat(E'## Minggu 🎯\n\n- [x] lari *pagi* dan \\_diam\\_\n\n| a | b |\n| - | - |\n| 日本 | é |\r\n', 400), '{"mood": "🙂"}', 'AT', 'AT')`,
		`INSERT INTO inbox_items (id, user_id, content, source, result_type, result_id, processed_at, created_at, updated_at, archived_at) VALUES
			('#651', $1, 'Beli kopi', 'app', NULL, NULL, NULL, 'AT', 'AT', NULL),
			('#652', $1, E'Ide\nbaru [[goal:#201]]', 'telegram', 'note', '#601', 'AT', 'AT', 'AT', NULL),
			('#653', $1, 'Old item', 'mcp', NULL, NULL, NULL, 'AT', 'AT', 'AT'),
			('#654', $1, 'Jam', 'app', 'wishlist_item', '#571', 'AT', 'AT', 'AT', NULL),
			('#655', $1, 'Tugas', 'app', 'task', '#703', 'AT', 'AT', 'AT', NULL),
			('#656', $1, 'Juara', 'app', 'achievement', '#502', 'AT', 'AT', 'AT', NULL)`,
		`INSERT INTO daily_logs (id, user_id, log_date, mood, mood_tags, note, gratitude, created_at, updated_at) VALUES
			('#751', $1, '2026-12-20', 4, '{produktif,"a, b"}', 'Hari yang baik [[note:#601]]', 'Kopi [[task:#701]]', 'AT', 'AT'),
			('#752', $1, '2026-12-21', NULL, '{}', '', '', 'AT', 'AT')`,
		`INSERT INTO reviews (id, user_id, kind, period_start, content, next_focus, completed_at, created_at, updated_at) VALUES
			('#801', $1, 'weekly', '2026-12-21', 'Lancar [[note:#601]]', 'Tidur cukup [[goal:#204]]', 'AT', 'AT', 'AT'),
			('#802', $1, 'monthly', '2026-12-01', '', '', NULL, 'AT', 'AT'),
			('#803', $1, 'yearly', '2026-01-01', 'Setahun', '', NULL, 'AT', 'AT')`,
		`INSERT INTO github_repos (id, user_id, github_id, full_name, description, language, url, private, fork, pushed_at, portfolio_candidate, in_timeline, missing_since, created_at, updated_at) VALUES
			('#851', $1, 42, 'octocat/app', 'An app', 'Go', 'https://github.com/octocat/app', true, true, 'AT', true, true, NULL, 'AT', 'AT'),
			('#852', $1, 43, 'octocat/gone', '', NULL, 'https://github.com/octocat/gone', false, false, NULL, false, NULL, 'AT', 'AT', 'AT')`,
		`INSERT INTO github_commit_days (repo_id, user_id, day, commits, last_commit_at, created_at, updated_at) VALUES
			('#851', $1, '2026-12-19', 0, 'AT', 'AT', 'AT'), ('#851', $1, '2026-12-20', 3, 'AT', 'AT', 'AT'), ('#852', $1, '2026-12-20', 1, 'AT', 'AT', 'AT')`,
		`INSERT INTO coding_days (id, user_id, day, last_active_at, created_at, updated_at) VALUES
			('#861', $1, '2026-12-20', 'AT', 'AT', 'AT'), ('#862', $1, '2026-12-21', 'AT', 'AT', 'AT')`,
		`INSERT INTO coding_times (coding_day_id, user_id, project, seconds) VALUES
			('#861', $1, 'viastra', 5400), ('#861', $1, 'Thesis', 90), ('#862', $1, 'viastra', 30)`,
		// The first two happen at once and only their order tells which is latest. The
		// third is written last, but its time is the earliest.
		`INSERT INTO timeline_events (id, user_id, occurred_at, event_type, entity_type, entity_id, entity_date, payload, created_at) VALUES
			('#901', $1, 'AT', 'task.reopened', 'task', '#703', NULL, '{"title": "Daftar lomba"}', 'AT'),
			('#902', $1, 'AT', 'task.completed', 'task', '#703', NULL, '{"title": "Daftar lomba"}', 'AT'),
			('#903', $1, '2026-12-19 15:00:00+00', 'task.completed', 'task', '#702', '2026-12-19', '{"title": "Peregangan"}', 'AT'),
			('#904', $1, 'AT', 'mood.recorded', 'daily_log', '#751', '2026-12-20', '{"mood": 4}', 'AT'),
			('#905', $1, 'AT', 'mood.cleared', 'daily_log', '#752', '2026-12-21', '{"mood": null}', 'AT'),
			('#906', $1, 'AT', 'milestone.completed', 'milestone', '#301', NULL, '{"title": "First 100 km"}', 'AT'),
			('#907', $1, 'AT', 'goal.completed', 'goal', '#204', NULL, '{"title": "Tidur cukup"}', 'AT'),
			('#908', $1, 'AT', 'note.created', 'note', '#601', NULL, '{"title": "Ide"}', 'AT'),
			('#909', $1, 'AT', 'achievement.created', 'achievement', '#502', '2026-12-19', '{"title": "Juara lomba"}', 'AT'),
			('#910', $1, 'AT', 'wishlist.fulfilled', 'wishlist_item', '#571', NULL, '{"title": "Jam lari"}', 'AT')`,
		`INSERT INTO timeline_events (id, user_id, occurred_at, event_type, source, entity_type, entity_id, entity_date, payload, created_at) VALUES
			('#911', $1, 'AT', 'commits.recorded', 'github', 'github_repo', '#851', '2026-12-20', '{"title": "octocat/app", "commits": 3}', 'AT'),
			('#912', $1, 'AT', 'commits.cleared', 'github', 'github_repo', '#851', '2026-12-19', '{}', 'AT'),
			('#913', $1, 'AT', 'coding.recorded', 'wakatime', 'coding_day', '#861', '2026-12-20', '{"seconds": 5460, "projects": ["viastra", "Thesis"]}', 'AT'),
			('#914', $1, 'AT', 'coding.cleared', 'wakatime', 'coding_day', '#862', '2026-12-21', '{}', 'AT')`,
		// The index that saving these texts leaves behind.
		`INSERT INTO links (user_id, source_type, source_id, target_type, target_id, position) VALUES
			($1, 'note', '#601', 'goal', '#201', 1), ($1, 'note', '#601', 'review', '#801', 2),
			($1, 'note', '#601', 'daily_log', '#751', 3), ($1, 'note', '#601', 'task', '#702', 4),
			($1, 'note', '#602', 'achievement', '#502', 1), ($1, 'note', '#602', 'vision_item', '#561', 2),
			($1, 'daily_log', '#751', 'note', '#601', 1), ($1, 'daily_log', '#751', 'task', '#701', 2),
			($1, 'review', '#801', 'note', '#601', 1)`,
	} {
		statement = seedID.ReplaceAllStringFunc(statement, func(ref string) string {
			n, err := strconv.Atoi(ref[1:])
			if err != nil {
				t.Fatal(err)
			}
			return id(n)
		})
		statement = instant.ReplaceAllString(statement, "'2026-12-20 15:04:05.123456+00'")
		a.exec(t, statement, a.user)
	}
}

var instant = regexp.MustCompile(`'AT'`)

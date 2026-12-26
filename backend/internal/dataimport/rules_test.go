package dataimport

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type (
	row  = map[string]any
	file map[string]any
)

// edited returns the document after a change.
func edited(t *testing.T, data string, change func(f file)) []byte {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(data))
	dec.UseNumber()
	var f file
	if err := dec.Decode(&f); err != nil {
		t.Fatal(err)
	}
	change(f)
	text, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func (f file) rows(table string) []any { return f[table].([]any) }

// find returns the number of the row with an ID, counting from 1.
func (f file) find(table string, n int) (int, row) {
	for i, r := range f.rows(table) {
		if r := r.(row); r["id"] == id(n) {
			return i + 1, r
		}
	}
	panic("no such row")
}

// Every rule that a module keeps, or that only the database keeps, also holds for a file.
func TestImportChecksEveryRule(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	// Some rules are about tomorrow, so this import runs at a fixed time.
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other").importing(Targets(), func(h *Handler) {
		h.service.now = func() time.Time { return testNow }
	})
	a.exec(t, "UPDATE users SET created_at = $1, updated_at = $1", testNow)
	owner.seed(t)
	_, data := owner.export(t)
	const secret = "zebra-secret"
	long := func(n int) string { return strings.Repeat("é", n) }

	for _, c := range []struct {
		table  string
		id     int
		change row
		field  string
		code   string
	}{
		{"areas", 101, row{"name": " "}, "", "invalid_name"},
		{"areas", 101, row{"name": long(51)}, "", "invalid_name"},
		{"areas", 101, row{"color": secret}, "", "invalid_color"},
		{"areas", 101, row{"icon": secret}, "", "invalid_icon"},
		{"areas", 101, row{"position": 2147483647}, "position", "invalid_value"},
		{"areas", 103, row{"archivedAt": nil}, "", "name_taken"},
		{"goals", 201, row{"title": "a\nb"}, "", "invalid_title"},
		{"goals", 201, row{"title": long(201)}, "", "invalid_title"},
		{"goals", 201, row{"description": long(10001)}, "", "invalid_description"},
		{"goals", 201, row{"description": "\x00"}, "", "invalid_description"},
		{"goals", 201, row{"endDate": "2025-12-31"}, "", "invalid_date_range"},
		{"goals", 201, row{"startDate": "-infinity"}, "startDate", "invalid_value"},
		{"goals", 201, row{"status": secret}, "", "invalid_status"},
		{"goals", 201, row{"progressType": secret}, "", "invalid_progress_type"},
		{"goals", 201, row{"targetValue": nil}, "", "invalid_target_value"},
		{"goals", 201, row{"targetValue": json.Number("0")}, "", "invalid_target_value"},
		{"goals", 201, row{"targetValue": json.Number("1.234")}, "", "invalid_target_value"},
		{"goals", 201, row{"unit": long(51)}, "", "invalid_unit"},
		{"goals", 203, row{"manualProgress": 101}, "", "invalid_manual_progress"},
		{"goals", 201, row{"completedAt": "2026-12-20T00:00:00Z"}, "completedAt", "invalid_value"},
		{"goals", 201, row{"areaId": id(999)}, "areaId", "unknown_reference"},
		{"goals", 201, row{"areaId": id(102)}, "areaId", "area_archived"},
		{"milestones", 301, row{"title": ""}, "", "invalid_title"},
		{"milestones", 301, row{"goalId": id(101)}, "goalId", "unknown_reference"},
		{"milestones", 301, row{"position": 0}, "position", "invalid_value"},
		{"goalProgressEntries", 401, row{"value": json.Number("1000000000000")}, "", "invalid_entry_value"},
		{"goalProgressEntries", 401, row{"note": long(10001)}, "", "invalid_entry_note"},
		{"goalProgressEntries", 401, row{"entryDate": "2026-12-26"}, "", "future_entry_date"},
		{"goalProgressEntries", 401, row{"goalId": id(301)}, "goalId", "unknown_reference"},
		{"achievements", 502, row{"title": ""}, "", "invalid_title"},
		{"achievements", 502, row{"description": long(10001)}, "", "invalid_description"},
		{"achievements", 502, row{"achievedOn": "2027-01-01"}, "", "date_in_future"},
		{"achievements", 502, row{"linkedinPostedOn": "2027-01-01"}, "", "invalid_linkedin_posted_on"},
		{"achievements", 502, row{"evidence": []any{row{"label": "a", "url": "javascript:alert(1)"}}}, "", "invalid_evidence"},
		{"achievements", 502, row{"evidence": []any{row{"label": "a", "url": "https://me@example.com"}}}, "", "invalid_evidence"},
		{"achievements", 502, row{"evidence": row{}}, "", "invalid_evidence"},
		{"achievements", 502, row{"source": secret}, "", "invalid_source"},
		{"achievements", 502, row{"source": "auto"}, "", "invalid_source"},
		{"achievements", 505, row{"source": "manual"}, "", "invalid_source"},
		{"achievements", 502, row{"withdrawnAt": "2026-12-20T00:00:00Z"}, "", "invalid_source"},
		{"achievements", 505, row{"goalId": id(202)}, "", "invalid_source"},
		{"achievements", 505, row{"milestoneId": id(301)}, "milestoneId", "invalid_value"},
		{"achievements", 505, row{"withdrawnAt": "2026-12-20T00:00:00Z"}, "withdrawnAt", "invalid_value"},
		{"achievements", 503, row{"withdrawnAt": nil}, "withdrawnAt", "invalid_value"},
		// Completed, but not one to celebrate.
		{"achievements", 505, row{"milestoneId": id(303)}, "withdrawnAt", "invalid_value"},
		{"affirmations", 551, row{"content": " "}, "", "invalid_content"},
		{"affirmations", 551, row{"content": long(501)}, "", "invalid_content"},
		{"visionItems", 561, row{"title": ""}, "", "invalid_title"},
		{"visionItems", 561, row{"imageUrl": "data:text/html,x"}, "", "invalid_image_url"},
		{"visionItems", 561, row{"areaId": id(201)}, "areaId", "unknown_reference"},
		{"visionItems", 561, row{"position": -1}, "position", "invalid_value"},
		{"wishlistItems", 571, row{"url": "ftp://example.com"}, "", "invalid_url"},
		{"wishlistItems", 571, row{"estimatedPrice": json.Number("0")}, "", "invalid_estimated_price"},
		{"wishlistItems", 571, row{"rewardGoalId": id(999)}, "rewardGoalId", "unknown_reference"},
		{"wishlistItems", 571, row{"promotedGoalId": id(999)}, "promotedGoalId", "unknown_reference"},
		{"tasks", 701, row{"title": long(201)}, "", "invalid_title"},
		{"tasks", 701, row{"notes": strings.Repeat("a", 200*1024+1)}, "", "invalid_notes"},
		{"tasks", 701, row{"areaId": id(101)}, "", "invalid_task_link"},
		{"tasks", 701, row{"milestoneId": id(999)}, "milestoneId", "unknown_reference"},
		{"tasks", 701, row{"dueDate": "1999-12-31"}, "", "invalid_date"},
		{"tasks", 702, row{"recurrenceRule": "FREQ=SECONDLY"}, "", "invalid_recurrence_rule"},
		{"tasks", 702, row{"recurrenceStart": nil}, "", "invalid_recurrence"},
		{"tasks", 702, row{"dueDate": "2026-12-31"}, "", "invalid_recurrence"},
		{"tasks", 702, row{"completedAt": "2026-12-20T00:00:00Z"}, "", "invalid_recurrence"},
		{"tasks", 701, row{"plannedDate": nil}, "", "invalid_plan"},
		{"tasks", 701, row{"plannedEnd": nil}, "", "invalid_plan"},
		{"tasks", 701, row{"plannedEnd": "23:00"}, "", "invalid_plan"},
		{"tasks", 701, row{"plannedDate": "1999-12-31"}, "", "invalid_plan"},
		{"tasks", 702, row{"plannedDate": "2026-12-31", "plannedStart": "08:00", "plannedEnd": "09:00"}, "", "invalid_recurrence"},
		{"calendarEvents", 681, row{"title": ""}, "", "invalid_title"},
		{"calendarEvents", 681, row{"notes": long(10001)}, "", "invalid_notes"},
		{"calendarEvents", 681, row{"areaId": id(201)}, "areaId", "unknown_reference"},
		{"calendarEvents", 681, row{"startsAt": nil}, "", "invalid_schedule"},
		{"calendarEvents", 681, row{"endsAt": "2027-01-07T08:00:00Z"}, "", "invalid_schedule"},
		{"calendarEvents", 681, row{"endsAt": "2028-02-01T08:00:00Z"}, "", "invalid_schedule"},
		{"calendarEvents", 681, row{"startsAt": "2027-01-07T08:00:30Z"}, "startsAt", "invalid_value"},
		{"calendarEvents", 681, row{"startsAt": "1999-01-07T08:00:00Z"}, "startsAt", "invalid_value"},
		{"calendarEvents", 681, row{"startsAt": secret}, "startsAt", "invalid_value"},
		{"calendarEvents", 681, row{"startDate": "2027-01-07", "endDate": "2027-01-07"}, "", "invalid_schedule"},
		{"calendarEvents", 682, row{"endDate": "2027-01-07"}, "", "invalid_schedule"},
		{"calendarEvents", 682, row{"startDate": "1999-12-31"}, "", "invalid_date"},
		{"calendarEvents", 682, row{"startTime": "08:00", "endTime": "09:00"}, "", "invalid_schedule"},
		{"calendarEvents", 681, row{"recurrenceRule": "FREQ=DAILY"}, "", "invalid_schedule"},
		{"calendarEvents", 683, row{"recurrenceRule": "FREQ=SECONDLY"}, "", "invalid_recurrence_rule"},
		{"calendarEvents", 683, row{"recurrenceRule": "freq=weekly"}, "", "invalid_recurrence_rule"},
		{"calendarEvents", 683, row{"recurrenceRule": "FREQ=WEEKLY;BYDAY=FR"}, "", "invalid_recurrence"},
		{"calendarEvents", 683, row{"endTime": nil}, "", "invalid_schedule"},
		{"calendarEvents", 683, row{"endTime": "07:00"}, "", "invalid_schedule"},
		{"notes", 601, row{"title": ""}, "", "invalid_title"},
		{"notes", 601, row{"body": strings.Repeat("a", 200*1024+1)}, "", "invalid_body"},
		{"notes", 601, row{"frontmatter": []any{}}, "", "invalid_frontmatter"},
		{"notes", 601, row{"frontmatter": row{"a": json.Number("1e9999999")}}, "", "invalid_frontmatter"},
		{"notes", 601, row{"frontmatter": row{"a": strings.Repeat("a", 16*1024)}}, "", "invalid_frontmatter"},
		{"inboxItems", 651, row{"content": ""}, "", "invalid_content"},
		{"inboxItems", 651, row{"source": secret}, "source", "invalid_value"},
		{"inboxItems", 652, row{"resultType": "goal", "resultId": id(201)}, "", "invalid_type"},
		{"inboxItems", 652, row{"resultType": "task"}, "resultId", "unknown_reference"},
		{"inboxItems", 652, row{"processedAt": nil}, "resultType", "invalid_value"},
		{"dailyLogs", 751, row{"mood": 6}, "", "invalid_mood"},
		{"dailyLogs", 751, row{"moodTags": []any{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}}, "", "invalid_mood_tags"},
		{"dailyLogs", 751, row{"moodTags": []any{nil}}, "", "invalid_mood_tags"},
		{"dailyLogs", 751, row{"note": long(20001)}, "", "invalid_note"},
		{"dailyLogs", 751, row{"gratitude": long(5001)}, "", "invalid_gratitude"},
		{"dailyLogs", 752, row{"logDate": "2026-12-26"}, "", "date_in_future"},
		{"dailyLogs", 752, row{"logDate": "2026-12-20"}, "logDate", "duplicate_date"},
		{"reviews", 801, row{"kind": secret}, "", "invalid_kind"},
		{"reviews", 801, row{"periodStart": "2026-12-22"}, "periodStart", "invalid_value"},
		{"reviews", 801, row{"periodStart": "2026-12-28"}, "", "date_in_future"},
		{"reviews", 801, row{"kind": "monthly", "periodStart": "2026-12-01"}, "periodStart", "duplicate_date"},
		{"reviews", 801, row{"content": strings.Repeat("a", 200*1024+1)}, "", "invalid_content"},
		{"reviews", 801, row{"nextFocus": long(201)}, "", "invalid_next_focus"},
		{"timelineEvents", 901, row{"eventType": secret}, "eventType", "invalid_value"},
		{"timelineEvents", 901, row{"entityType": "goal"}, "entityType", "invalid_value"},
		{"timelineEvents", 901, row{"entityId": id(201)}, "entityId", "unknown_reference"},
		{"timelineEvents", 901, row{"source": secret}, "source", "invalid_value"},
		{"timelineEvents", 901, row{"eventOrder": json.Number("0")}, "eventOrder", "invalid_value"},
		{"timelineEvents", 902, row{"eventOrder": 1}, "eventOrder", "invalid_value"},
		{"timelineEvents", 901, row{"payload": row{"title": "a", "x": secret}}, "payload", "invalid_value"},
		{"timelineEvents", 901, row{"payload": row{"title": long(201)}}, "payload", "invalid_value"},
		{"timelineEvents", 904, row{"payload": row{"mood": 6}}, "payload", "invalid_value"},
		{"timelineEvents", 905, row{"payload": row{"mood": 3}}, "payload", "invalid_value"},
		{"timelineEvents", 904, row{"entityDate": nil}, "entityDate", "invalid_value"},
		{"timelineEvents", 907, row{"entityDate": "2026-12-20"}, "entityDate", "invalid_value"},
		{"timelineEvents", 911, row{"source": "app"}, "source", "invalid_value"},
		{"timelineEvents", 911, row{"entityDate": nil}, "entityDate", "invalid_value"},
		{"timelineEvents", 911, row{"payload": row{"title": "a", "commits": 0}}, "payload", "invalid_value"},
		{"timelineEvents", 911, row{"payload": row{"title": "a"}}, "payload", "invalid_value"},
		{"timelineEvents", 911, row{"entityId": id(861)}, "entityId", "unknown_reference"},
		{"timelineEvents", 912, row{"payload": row{"title": secret}}, "payload", "invalid_value"},
		{"timelineEvents", 913, row{"payload": row{"seconds": 60, "projects": []any{"a", "b", "c", "d"}}}, "payload", "invalid_value"},
		{"timelineEvents", 913, row{"payload": row{"seconds": 60}}, "payload", "invalid_value"},
		{"githubRepos", 852, row{"githubId": 42}, "githubId", "invalid_value"},
		{"githubRepos", 851, row{"fullName": "no-owner"}, "fullName", "invalid_value"},
		{"githubRepos", 851, row{"url": "javascript:alert(1)"}, "url", "invalid_value"},
		{"githubRepos", 851, row{"description": "a\nb"}, "description", "invalid_value"},
		{"githubRepos", 851, row{"language": ""}, "language", "invalid_value"},
		{"codingDays", 862, row{"day": "2026-12-20"}, "day", "invalid_value"},
		{"timelineEvents", 901, row{"occurredAt": "2030-01-01T00:00:00Z"}, "occurredAt", "invalid_value"},
	} {
		var want archive.Problem
		body := edited(t, data, func(f file) {
			n, r := f.find(c.table, c.id)
			if c.change["eventOrder"] == 1 {
				_, other := f.find(c.table, 901)
				c.change["eventOrder"] = other["eventOrder"]
				// The later one of the two in the file is reported.
				if m, _ := f.find(c.table, 901); m > n {
					t.Fatal("the order of the file changed")
				}
			}
			for column, value := range c.change {
				r[column] = value
			}
			want = archive.Problem{Table: c.table, Row: n, ID: id(c.id), Field: c.field, Code: c.code}
		})
		result := target.dryRun(t, body, http.StatusUnprocessableEntity)
		// A changed parent can make its children wrong too. The first problem is the cause.
		if result.Error != "invalid_data" || len(result.Problems) == 0 || result.Problems[0] != want {
			t.Errorf("%s %.80v: %s %+v, want first %+v", c.table, c.change, result.Error, result.Problems, want)
		}
	}

	// Rows without an ID, whole members and whatever is not in the tables above.
	for name, c := range map[string]struct {
		change func(f file)
		want   archive.Problem
	}{
		"occurrence of nothing": {func(f file) { f.rows("taskOccurrences")[0].(row)["taskId"] = id(201) },
			archive.Problem{Table: "taskOccurrences", Row: 1, Field: "taskId", Code: "unknown_reference"}},
		"occurrence twice": {func(f file) { f.rows("taskOccurrences")[1].(row)["occurrenceDate"] = "2026-12-19" },
			archive.Problem{Table: "taskOccurrences", Row: 2, Code: "invalid_occurrence"}},
		"occurrence status": {func(f file) { f.rows("taskOccurrences")[0].(row)["status"] = secret },
			archive.Problem{Table: "taskOccurrences", Row: 1, Code: "invalid_status"}},
		"occurrence year": {func(f file) { f.rows("taskOccurrences")[2].(row)["occurrenceDate"] = "2100-01-01" },
			archive.Problem{Table: "taskOccurrences", Row: 3, Code: "invalid_date"}},
		"occurrence done tomorrow": {func(f file) { f.rows("taskOccurrences")[0].(row)["occurrenceDate"] = "2026-12-26" },
			archive.Problem{Table: "taskOccurrences", Row: 1, Code: "date_in_future"}},
		"occurrence done never": {func(f file) { f.rows("taskOccurrences")[0].(row)["completedAt"] = nil },
			archive.Problem{Table: "taskOccurrences", Row: 1, Field: "completedAt", Code: "invalid_value"}},
		"occurrence moved badly": {func(f file) { f.rows("taskOccurrences")[1].(row)["plannedStart"] = "08:00" },
			archive.Problem{Table: "taskOccurrences", Row: 2, Code: "invalid_plan"}},
		"occurrence done on a later day": {func(f file) { f.rows("taskOccurrences")[1].(row)["plannedDate"] = "2026-12-26" },
			archive.Problem{Table: "taskOccurrences", Row: 2, Code: "date_in_future"}},
		"two occurrences moved to one day": {func(f file) {
			f.rows("taskOccurrences")[0].(row)["plannedDate"] = "2026-12-18"
			f.rows("taskOccurrences")[1].(row)["plannedDate"] = "2026-12-18"
		}, archive.Problem{Table: "taskOccurrences", Row: 2, Code: "invalid_occurrence"}},
		"change of nothing": {func(f file) { f.rows("calendarEventOccurrences")[0].(row)["eventId"] = id(701) },
			archive.Problem{Table: "calendarEventOccurrences", Row: 1, Field: "eventId", Code: "unknown_reference"}},
		"change of an event that happens once": {func(f file) { f.rows("calendarEventOccurrences")[0].(row)["eventId"] = id(681) },
			archive.Problem{Table: "calendarEventOccurrences", Row: 1, Code: "invalid_occurrence"}},
		"change on another day": {func(f file) { f.rows("calendarEventOccurrences")[0].(row)["occurrenceDate"] = "2027-01-15" },
			archive.Problem{Table: "calendarEventOccurrences", Row: 1, Code: "invalid_occurrence"}},
		"change twice": {func(f file) { f.rows("calendarEventOccurrences")[1].(row)["occurrenceDate"] = "2027-01-14" },
			archive.Problem{Table: "calendarEventOccurrences", Row: 2, Code: "invalid_occurrence"}},
		"change without one": {func(f file) { f.rows("calendarEventOccurrences")[1].(row)["cancelled"] = false },
			archive.Problem{Table: "calendarEventOccurrences", Row: 2, Code: "invalid_occurrence"}},
		"move without hours": {func(f file) {
			f.rows("calendarEventOccurrences")[0].(row)["startTime"] = nil
			f.rows("calendarEventOccurrences")[0].(row)["endTime"] = nil
		}, archive.Problem{Table: "calendarEventOccurrences", Row: 1, Code: "invalid_schedule"}},
		"move that ends first": {func(f file) { f.rows("calendarEventOccurrences")[0].(row)["endTime"] = "09:00" },
			archive.Problem{Table: "calendarEventOccurrences", Row: 1, Code: "invalid_schedule"}},
		"fourth focus": {func(f file) { f.rows("dailyFocus")[0].(row)["position"] = 4 },
			archive.Problem{Table: "dailyFocus", Row: 1, Code: "invalid_focus"}},
		"focus slot twice": {func(f file) { f.rows("dailyFocus")[2].(row)["position"] = 1 },
			archive.Problem{Table: "dailyFocus", Row: 3, Code: "invalid_focus"}},
		"focus task twice": {func(f file) { f.rows("dailyFocus")[2].(row)["taskId"] = id(701) },
			archive.Problem{Table: "dailyFocus", Row: 3, Code: "invalid_focus"}},
		"focus later": {func(f file) { f.rows("dailyFocus")[0].(row)["focusDate"] = "2026-12-26" },
			archive.Problem{Table: "dailyFocus", Row: 1, Code: "invalid_focus_date"}},
		"ID twice": {func(f file) { f["notes"] = append(f.rows("notes"), f.rows("notes")[0]) },
			archive.Problem{Table: "notes", Row: 5, ID: id(601), Field: "id", Code: "duplicate_id"}},
		"time zone": {func(f file) { f["profile"].(row)["timeZone"] = "Asia/Nowhere" },
			archive.Problem{Table: "profile", Code: "invalid_time_zone"}},
		"locale":     {func(f file) { f["profile"].(row)["locale"] = "fr" }, archive.Problem{Table: "profile", Code: "invalid_locale"}},
		"no profile": {func(f file) { f["profile"] = nil }, archive.Problem{Table: "profile", Code: "invalid_row"}},
		"quiet hours": {func(f file) { f["notificationSettings"].(row)["quietEnd"] = nil },
			archive.Problem{Table: "notificationSettings", Code: "invalid_quiet_hours"}},
		"no quiet hours at all": {func(f file) { f["notificationSettings"].(row)["quietEnd"] = "22:00" },
			archive.Problem{Table: "notificationSettings", Code: "invalid_quiet_hours"}},
		"clock": {func(f file) { f["notificationSettings"].(row)["checkInTime"] = "25:00" },
			archive.Problem{Table: "notificationSettings", Field: "checkInTime", Code: "invalid_value"}},
		"missing table": {func(f file) { delete(f, "tasks") }, archive.Problem{Table: "tasks", Code: "missing_table"}},
		"newer table":   {func(f file) { f["rewards"] = []any{} }, archive.Problem{Table: "rewards", Code: "unknown_table"}},
		"newer column": {func(f file) { f.rows("areas")[0].(row)["mood"] = 1 },
			archive.Problem{Table: "areas", Row: 1, ID: id(101), Field: "mood", Code: "unknown_column"}},
	} {
		result := target.dryRun(t, edited(t, data, c.change), http.StatusUnprocessableEntity)
		if len(result.Problems) == 0 || result.Problems[0] != c.want {
			t.Errorf("%s: %+v, want first %+v", name, result.Problems, c.want)
		}
	}

	// A problem in a real import writes nothing, and no value of the file is logged.
	response := target.wantRefused(t, edited(t, data, func(f file) {
		f.rows("timelineEvents")[0].(row)["source"] = secret
	}), http.StatusUnprocessableEntity, "invalid_data")
	if len(response.Problems) != 1 {
		t.Errorf("problems = %+v", response.Problems)
	}
	if text := a.logs.String(); text != "" {
		t.Errorf("logged %s", text)
	}

	// The same document without a mistake is fine, also when it is older than some tables.
	older := edited(t, data, beforeAchievements)
	if got := target.dryRun(t, older, http.StatusOK); !reflect.DeepEqual(got, invalidResponse{}) {
		t.Errorf("older file: %+v", got)
	}
	// The focus can be planned for tomorrow, which has begun already somewhere else.
	planned := edited(t, data, func(f file) { f.rows("dailyFocus")[0].(row)["focusDate"] = "2026-12-25" })
	if got := target.dryRun(t, planned, http.StatusOK); !reflect.DeepEqual(got, invalidResponse{}) {
		t.Errorf("planned focus: %+v", got)
	}
	if got := target.dryRun(t, []byte(data), http.StatusOK); !reflect.DeepEqual(got, invalidResponse{}) {
		t.Errorf("valid file: %+v", got)
	}
}

// beforeAchievements leaves what an export had before achievements and manifesting.
func beforeAchievements(f file) {
	for _, table := range []string{"achievements", "affirmations", "visionItems", "wishlistItems", "calendarEvents", "calendarEventOccurrences"} {
		delete(f, table)
	}
	f["inboxItems"] = f.rows("inboxItems")[:1]
	f["timelineEvents"] = slices.DeleteFunc(f.rows("timelineEvents"), func(event any) bool {
		kind := event.(row)["entityType"]
		return kind == "achievement" || kind == "wishlist_item"
	})
}

func (a account) dryRun(t *testing.T, body []byte, status int) invalidResponse {
	t.Helper()
	rec := a.send(t, http.MethodPost, "/api/import", body)
	var response invalidResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if rec.Code != status {
		t.Errorf("status = %d, want %d: %.300s", rec.Code, status, rec.Body)
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("zebra")) {
		t.Errorf("the answer quotes a value: %s", rec.Body)
	}
	return response
}

package calendar

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

// Each occurrence of a rule with COUNT takes counting from its start. Doing that again
// for every row took a millisecond each.
func TestImportCountsEachRuleOnce(t *testing.T) {
	const rows = 10_000
	const id, at = "019b0683-0000-7000-8000-000000000683", `"createdAt":"2026-12-20T15:04:05Z","updatedAt":"2026-12-20T15:04:05Z"`
	var data strings.Builder
	fmt.Fprintf(&data, `{"format":"viastra-export/v1","calendarEvents":[{"id":%q,"areaId":null,"title":"Long","notes":"","startsAt":null,"endsAt":null,
		"startDate":"2000-01-01","endDate":"2000-01-01","startTime":null,"endTime":null,"recurrenceRule":"FREQ=DAILY;COUNT=36500",%s,"archivedAt":null}],
		"calendarEventOccurrences":[`, id, at)
	first := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -rows)
	for i := range rows {
		if i > 0 {
			data.WriteString(",")
		}
		fmt.Fprintf(&data, `{"eventId":%q,"occurrenceDate":%q,"cancelled":true,"startDate":null,"endDate":null,"startTime":null,"endTime":null,%s}`,
			id, first.AddDate(0, 0, i).Format(time.DateOnly), at)
	}
	data.WriteString("]}")
	in, problems, err := archive.Open([]byte(data.String()), time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err, problems)
	}
	start := time.Now()
	Import(pgtype.UUID{Valid: true}, in)
	took := time.Since(start)
	if problems, _ := in.Finish(); len(problems) > 0 {
		t.Fatalf("problems = %+v", problems[0])
	}
	if took > 4*time.Second {
		t.Errorf("reading %d changes took %s", rows, took)
	}
}

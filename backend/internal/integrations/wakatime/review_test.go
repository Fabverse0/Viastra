package wakatime

import (
	"slices"
	"testing"
	"time"
)

func (a *app) codeEveryDay() (timeline []string) {
	for _, date := range []string{"2026-12-21", "2026-12-22", "2026-12-23", "2026-12-24", "2026-12-25", "2026-12-26"} {
		a.code("a", date+" 10:00:00", date+" 11:00:00")
		timeline = append([]string{date + " 60 a"}, timeline...)
	}
	return timeline
}

func TestTroubleWithOneDate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	all := a.codeEveryDay()
	a.connect()
	// The 23rd fails. The 22nd needs it for the hours after midnight.
	a.waka.status["2026-12-23"] = 500
	a.syncAfter(0)
	a.wantTimeline("one date fails", all[0], all[1], all[2], all[5])
	a.want(200, "GET", "/api/integrations", "", `"status":"connected"`, `"lastSyncedAt":"20`)
	a.waka.status = map[string]int{}
	a.syncAfter(syncInterval)
	a.wantTimeline("later", all...)
}

// A slow service still delivers the newest days.
func TestCutOffRunKeepsWhatItHas(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	all := a.codeEveryDay()
	a.connect()
	ctx, cancel := a.cancelled()
	a.waka.during = func() {
		if len(a.waka.requests) == 4 {
			cancel()
		}
	}
	a.waka.requests = nil
	_ = a.job(ctx)
	a.wantTimeline("cut off", all[:3]...)
}

// Without data for any earlier date, nobody can tell an empty day from a short history.
func TestEmptyDaysBeyondTheHistory(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	all := a.codeEveryDay()
	a.code("night", "2026-12-24 00:30:00", "2026-12-24 01:00:00") // The 23rd.
	all[3] = "2026-12-23 90 a+night"
	a.connect()
	a.syncAfter(0)
	a.wantTimeline("first", all...)
	work := a.waka.work
	// The plan shows nothing before the 24th, and says so with an empty answer.
	a.waka.work = slices.Concat(work[3:])
	a.syncAfter(syncInterval)
	a.wantTimeline("short history", all...)
	// An empty day between two others is a correction.
	a.waka.work = slices.Concat(work[:4], work[5:])
	a.syncAfter(syncInterval)
	a.wantTimeline("corrected", slices.Concat(all[:1], all[2:])...)
}

func TestPlanWithoutToday(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.waka.status["2026-12-26"] = 402
	a.want(422, "POST", "/api/integrations/wakatime/connect", `{"token":"`+testToken+`"}`, "missing_permission")
	delete(a.waka.status, "2026-12-26")
	a.connect()
	a.waka.status["2026-12-26"] = 402
	a.syncAfter(time.Minute)
	a.want(200, "GET", "/api/integrations", "", `"status":"needs_reconnect","reason":"missing_permission"`)
}

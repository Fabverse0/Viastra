package manifesting_test

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/manifesting"
)

const affirmationsPath = "/api/affirmations"

// at is a moment in the default time zone of a user.
func at(t *testing.T, local string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	moment, err := time.ParseInLocation("2006-01-02 15:04:05", local, loc)
	if err != nil {
		t.Fatal(err)
	}
	return moment
}

func (p *person) affirm(t *testing.T, content string) string {
	t.Helper()
	return affirmationsPath + "/" + p.create(t, affirmationsPath, `{"content":"`+content+`"}`)
}

func (p *person) daily(t *testing.T) manifesting.DailyAffirmation {
	t.Helper()
	return decode[manifesting.DailyAffirmation](t, p.send(t, http.MethodGet, affirmationsPath+"/today", "", 200))
}

// today returns the affirmation of the day, which must exist.
func (p *person) today(t *testing.T) string {
	t.Helper()
	daily := p.daily(t)
	if daily.Affirmation == nil {
		t.Fatalf("no affirmation on %s", daily.Date)
	}
	return daily.Affirmation.Content
}

func TestAffirmationChangesAtThree(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	a.now = at(t, "2027-03-01 12:00:00")
	p.affirm(t, "A")
	p.affirm(t, "B")

	a.now = at(t, "2027-03-05 03:00:00")
	first := p.today(t)
	for _, moment := range []string{"2027-03-05 12:00:00", "2027-03-05 23:59:59", "2027-03-06 00:00:00", "2027-03-06 02:59:59"} {
		a.now = at(t, moment)
		daily := p.daily(t)
		if daily.Date != "2027-03-05" || daily.Affirmation == nil || daily.Affirmation.Content != first {
			t.Fatalf("%s: got %+v, want %s on 2027-03-05", moment, daily, first)
		}
	}
	a.now = at(t, "2027-03-06 03:00:00")
	if daily := p.daily(t); daily.Date != "2027-03-06" || daily.Affirmation == nil || daily.Affirmation.Content == first {
		t.Fatalf("after 03:00: got %+v, want the other affirmation on 2027-03-06", daily)
	}
}

func TestEveryAffirmationTakesItsTurn(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	a.now = at(t, "2027-02-20 12:00:00")
	for _, content := range []string{"A", "B", "C"} {
		p.affirm(t, content)
	}
	var seen []string
	for range 6 {
		a.now = a.now.AddDate(0, 0, 1)
		seen = append(seen, p.today(t))
	}
	if !slices.Equal(seen[:3], seen[3:]) {
		t.Fatalf("the second round differs from the first: %v", seen)
	}
	round := slices.Sorted(slices.Values(seen[:3]))
	if !slices.Equal(round, []string{"A", "B", "C"}) {
		t.Fatalf("one round = %v, want each once", seen[:3])
	}
}

// The affirmation of the day may only change when that one is archived.
func TestTodaysAffirmationStaysWhileOthersChange(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	a.now = at(t, "2027-03-01 12:00:00")
	paths := map[string]string{}
	for _, content := range []string{"A", "B", "C", "D"} {
		paths[content] = p.affirm(t, content)
	}
	a.now = at(t, "2027-03-02 12:00:00")
	// Archived the day before, to be restored below.
	restored := "A"
	p.patch(t, paths[restored], `{"archived":true}`)

	for day := range 6 {
		a.now = at(t, "2027-03-03 03:00:00").AddDate(0, 0, day)
		want := p.today(t)
		stays := func(after string) {
			t.Helper()
			if got := p.today(t); got != want {
				t.Fatalf("day %d, after %s: %s, want %s", day, after, got, want)
			}
		}
		extra := p.affirm(t, "extra")
		stays("adding one")
		if day == 0 {
			p.patch(t, paths[restored], `{"archived":false}`)
			stays("restoring one")
		}
		other := "B"
		if want == other {
			other = "C"
		}
		p.patch(t, paths[other], `{"archived":true}`)
		stays("archiving another")
		p.patch(t, paths[other], `{"archived":false}`)
		stays("restoring it on the same day")
		p.patch(t, extra, `{"archived":true}`)
		stays("archiving the new one")
	}
}

// Adding affirmations now and then must not make the older ones wait much longer
// than one round.
func TestNewAffirmationsDoNotDelayOlderOnes(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	a.now = at(t, "2027-01-01 12:00:00")
	added := 0
	add := func() {
		p.affirm(t, strconv.Itoa(added))
		added++
	}
	for range 3 {
		add()
	}
	waiting := map[string]int{}
	for day := range 90 {
		a.now = a.now.AddDate(0, 0, 1)
		for i := range added {
			waiting[strconv.Itoa(i)]++
		}
		waiting[p.today(t)] = 0
		for content, days := range waiting {
			if days >= added {
				t.Fatalf("day %d: affirmation %s did not show for %d days, with %d affirmations", day, content, days, added)
			}
		}
		if day%5 == 0 {
			a.now = a.now.Add(time.Second)
			add()
		}
	}
}

func TestAffirmationFollowsTheUsersTimeZone(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	if _, err := a.db.Exec(t.Context(), "UPDATE users SET time_zone = 'America/New_York'"); err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	a.now = time.Date(2027, 3, 1, 12, 0, 0, 0, loc)
	p.affirm(t, "A")
	p.affirm(t, "B")
	for _, tc := range []struct {
		at         time.Time
		date, want string
	}{
		{time.Date(2027, 3, 1, 13, 0, 0, 0, loc), "2027-03-01", "A"},
		{time.Date(2027, 3, 2, 2, 59, 59, 0, loc), "2027-03-01", "A"},
		{time.Date(2027, 3, 2, 3, 0, 0, 0, loc), "2027-03-02", "B"},
	} {
		a.now = tc.at
		if daily := p.daily(t); daily.Date != tc.date || daily.Affirmation == nil || daily.Affirmation.Content != tc.want {
			t.Fatalf("%s: %+v, want %s on %s", tc.at, daily, tc.want, tc.date)
		}
	}
}

func TestArchivingTodaysAffirmation(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	if daily := p.daily(t); daily.Affirmation != nil || daily.Date == "" {
		t.Fatalf("without affirmations: %+v", daily)
	}
	if body := p.send(t, http.MethodGet, affirmationsPath+"/today", "", 200).Body.String(); !strings.Contains(body, `"affirmation":null`) {
		t.Fatalf("body = %s", body)
	}
	a.now = at(t, "2027-03-01 12:00:00")
	paths := map[string]string{"A": p.affirm(t, "A")}
	if got := p.today(t); got != "A" {
		t.Fatalf("the first day shows %s, want A", got)
	}
	paths["B"] = p.affirm(t, "B")
	if got := p.today(t); got != "A" {
		t.Fatalf("a second one on the first day changed it to %s", got)
	}

	a.now = at(t, "2027-03-02 12:00:00")
	first := p.today(t)
	p.patch(t, paths[first], `{"archived":true}`)
	a.now = a.now.Add(time.Second)
	second := p.today(t)
	if second == first {
		t.Fatal("an archived affirmation is still shown")
	}
	p.patch(t, paths[first], `{"archived":false}`)
	if got := p.today(t); got != second {
		t.Fatalf("restoring the first one changed the day again: %s, want %s", got, second)
	}
	p.patch(t, paths[first], `{"archived":true}`)
	p.patch(t, paths[second], `{"archived":true}`)
	if daily := p.daily(t); daily.Affirmation != nil {
		t.Fatalf("all archived: %+v", daily.Affirmation)
	}
	p.affirm(t, "new")
	if got := p.today(t); got != "new" {
		t.Fatalf("got %s, want new", got)
	}
}

func TestAffirmationsAreWrittenAndArchived(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	contents := func(query string) (got []string) {
		t.Helper()
		body := decode[struct{ Affirmations []manifesting.Affirmation }](t, p.send(t, http.MethodGet, affirmationsPath+query, "", 200))
		if body.Affirmations == nil {
			t.Fatal("affirmations must be an array")
		}
		for _, affirmation := range body.Affirmations {
			got = append(got, affirmation.Content)
		}
		return got
	}
	if got := contents(""); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	first := p.affirm(t, `  one\ntwo  `)
	second := p.affirm(t, "second")
	if got := contents(""); !slices.Equal(got, []string{"second", "one\ntwo"}) {
		t.Fatalf("got %q", got)
	}
	edited := decode[manifesting.Affirmation](t, p.patch(t, first, `{"content":"edited","archived":true}`))
	if edited.Content != "edited" || edited.ArchivedAt == nil {
		t.Fatalf("edited = %+v", edited)
	}
	// Archiving again keeps the time, and an empty edit changes nothing.
	for _, body := range []string{`{"archived":true}`, `{}`} {
		again := decode[manifesting.Affirmation](t, p.patch(t, first, body))
		if again.ArchivedAt == nil || !again.ArchivedAt.Equal(*edited.ArchivedAt) || again.Content != "edited" {
			t.Fatalf("%s: %+v, want %+v", body, again, edited)
		}
	}
	if active, archived := contents("?archived=false"), contents("?archived=true"); !slices.Equal(active, []string{"second"}) || !slices.Equal(archived, []string{"edited"}) {
		t.Fatalf("active = %q, archived = %q", active, archived)
	}
	p.patch(t, first, `{"archived":false}`)
	if got := decode[manifesting.Affirmation](t, p.send(t, http.MethodGet, first, "", 200)); got.ArchivedAt != nil {
		t.Fatalf("restored = %+v", got)
	}

	p.refuse(t, http.MethodGet, affirmationsPath+"?archived=yes", "", 422, "invalid_archived")
	long := strings.Repeat("é", 500)
	p.affirm(t, long)
	for _, content := range []string{"", "  ", long + "é", `a\u0000b`} {
		p.refuse(t, http.MethodPost, affirmationsPath, `{"content":"`+content+`"}`, 422, "invalid_content")
		p.refuse(t, http.MethodPatch, second, `{"content":"`+content+`"}`, 422, "invalid_content")
	}
	p.refuse(t, http.MethodPost, affirmationsPath, `{}`, 422, "invalid_content")
	for _, body := range []string{`{"content":null}`, `{"content":1}`, `{"text":"a"}`, `[]`, ``} {
		p.refuse(t, http.MethodPost, affirmationsPath, body, 400, "invalid_json")
	}

	for _, path := range []string{second, affirmationsPath + "/" + missingID, affirmationsPath + "/nope"} {
		other.refuse(t, http.MethodGet, path, "", 404, "not_found")
		other.refuse(t, http.MethodPatch, path, `{"content":"stolen"}`, 404, "not_found")
		other.refuse(t, http.MethodPatch, path, `{}`, 404, "not_found")
	}
	if daily := other.daily(t); daily.Affirmation != nil {
		t.Fatalf("another user sees %+v", daily.Affirmation)
	}
}

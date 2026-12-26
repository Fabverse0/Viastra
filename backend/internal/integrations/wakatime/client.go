// Package wakatime stores the coding time of a user per project and day, because the
// free plan of WakaTime shows only a short history. It owns the coding_days and
// coding_times tables. See ADR 0023.
package wakatime

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/integrations/outbound"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const (
	apiHost = "api.wakatime.com"
	apiBase = "https://" + apiHost + "/api/v1"
	// One day of durations is usually a few kilobytes.
	maxAnswer = 4 << 20

	maxProjectRunes = 200
	unnamedProject  = "Unknown"
	// maxSeconds is what the table accepts: a day has up to 25 hours.
	maxSeconds = 25 * 60 * 60
)

var (
	validToken = regexp.MustCompile(`^waka_tok_[A-Za-z0-9_.-]{5,500}$`)
	apiKey     = regexp.MustCompile(`^(waka_)?[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
)

type client struct {
	out *outbound.Client
	now func() time.Time
}

// A session is an uninterrupted time in one project.
type session struct {
	Project  *string `json:"project"`
	Start    float64 `json:"time"`
	Duration float64 `json:"duration"`
}

// sessions returns those of one calendar date in a time zone. shown is false when the
// plan of the user does not include a date that long ago.
func (c client) sessions(ctx context.Context, token secret.Text, date time.Time, zone string, latest bool) (found []session, shown bool, err error) {
	query := url.Values{"date": {date.Format(time.DateOnly)}, "timezone": {zone}}
	answer, err := c.out.Get(ctx, apiBase+"/users/current/durations?"+query.Encode(), token, http.Header{"Accept": {"application/json"}})
	if err != nil {
		return nil, false, err
	}
	switch {
	case answer.Status == http.StatusOK:
		var body struct {
			Data []session `json:"data"`
		}
		err := answer.Decode(&body)
		return body.Data, true, err
	case answer.Status == http.StatusUnauthorized:
		return nil, false, integrations.RefusedError{Reason: integrations.ReasonTokenRefused}
	case answer.Status == http.StatusTooManyRequests, answer.Status == http.StatusFound:
		// The documentation says that a redirect can stand for too many requests.
		return nil, false, integrations.LimitedError{Until: answer.RetryAt(c.now())}
	case latest && (answer.Status == http.StatusForbidden || answer.Status == http.StatusPaymentRequired):
		return nil, false, integrations.RefusedError{Reason: integrations.ReasonMissingPermission}
	case answer.Status == http.StatusForbidden, answer.Status == http.StatusPaymentRequired:
		return nil, false, nil
	default:
		return nil, false, answer.Error()
	}
}

// total adds up the seconds of all projects.
func (d *codingDay) total() (sum int64) {
	for _, spent := range d.seconds() {
		sum += int64(spent)
	}
	return sum
}

// codingDay is the time per project on one of the user's days.
type codingDay struct {
	projects map[string]time.Duration
	last     time.Time
}

// split adds the sessions of a calendar date to the user's days. What lies outside the
// date is left out, because the answer for the next date has it as well.
func split(days map[time.Time]*codingDay, sessions []session, date time.Time, loc *time.Location) {
	y, m, d := date.Date()
	from, until := time.Date(y, m, d, 0, 0, 0, 0, loc), time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	for _, s := range sessions {
		if !(s.Duration > 0 && s.Duration <= 2*maxSeconds) || !(s.Start > 0 && s.Start < math.MaxInt32) {
			continue
		}
		start := time.UnixMicro(int64(s.Start * 1e6))
		end := start.Add(time.Duration(s.Duration * float64(time.Second)))
		if start.Before(from) {
			start = from
		}
		if end.After(until) {
			end = until
		}
		for start.Before(end) {
			today := day.Of(start, loc)
			_, over := day.Range(today, loc)
			stop := end
			if stop.After(over) {
				stop = over
			}
			into := days[today]
			if into == nil {
				into = &codingDay{projects: map[string]time.Duration{}}
				days[today] = into
			}
			into.projects[projectName(s.Project)] += stop.Sub(start)
			// The end itself can already be the next day.
			if last := stop.Add(-time.Microsecond); last.After(into.last) {
				into.last = last
			}
			start = stop
		}
	}
}

// seconds rounds the times and leaves out projects without a full second.
func (d *codingDay) seconds() map[string]int32 {
	rounded := map[string]int32{}
	if d == nil {
		return rounded
	}
	for project, spent := range d.projects {
		if whole := int32(min(spent.Round(time.Second)/time.Second, maxSeconds)); whole > 0 { //nolint:gosec // At most maxSeconds.
			rounded[project] = whole
		}
	}
	return rounded
}

func projectName(raw *string) string {
	if raw == nil {
		return unnamedProject
	}
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(*raw, "")))
	if runes := []rune(name); len(runes) > maxProjectRunes {
		name = strings.TrimSpace(string(runes[:maxProjectRunes]))
	}
	if name == "" {
		return unnamedProject
	}
	return name
}

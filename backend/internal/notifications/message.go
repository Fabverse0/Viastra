package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/i18n"
	"github.com/Fabverse0/viastra/backend/internal/platform/webpush"
)

const (
	topicTest = "test"
	testTTL   = 5 * time.Minute
)

var (
	checkInTitle = i18n.Text{ID: "Check-in harian", EN: "Daily check-in"}
	checkInBody  = i18n.Text{ID: "Bagaimana harimu? Catat sebentar sebelum istirahat.", EN: "How was your day? Take a moment to write it down."}
	testTitle    = i18n.Text{ID: "Notifikasi percobaan", EN: "Test notification"}
	testBody     = i18n.Text{ID: "Notifikasi Viastra sampai di perangkat ini.", EN: "Viastra notifications reach this device."}
)

// payload is what the service worker reads. See frontend/src/service-worker.
type payload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	// Tag makes a repeated notification replace the first one instead of adding to it.
	Tag  string `json:"tag"`
	URL  string `json:"url"`
	Lang string `json:"lang"`
}

func (p payload) message(topic string, ttl time.Duration, urgency webpush.Urgency) (webpush.Message, error) {
	body, err := json.Marshal(p)
	if err != nil {
		return webpush.Message{}, fmt.Errorf("encode notification: %w", err)
	}
	return webpush.Message{Payload: body, TTL: ttl, Urgency: urgency, Topic: topic}, nil
}

func testMessage(locale string) (webpush.Message, error) {
	return payload{
		Title: testTitle.In(locale), Body: testBody.In(locale), Tag: topicTest, URL: "/settings", Lang: locale,
	}.message(topicTest, testTTL, webpush.UrgencyHigh)
}

// compose writes the notification of a notice. It returns nil when there is nothing
// to say. affirmation is valid when the text shows that affirmation.
func (p *Push) compose(ctx context.Context, user auth.User, due notice, now time.Time) (text *payload, affirmation pgtype.UUID, err error) {
	text = &payload{Tag: due.kind + ":" + due.day.Format(time.DateOnly), URL: "/", Lang: user.Locale}
	switch due.kind {
	case kindCheckIn:
		written, err := p.checkIns.CheckedIn(ctx, user.ID, due.day)
		if err != nil || written {
			return nil, affirmation, err
		}
		text.Title, text.Body, text.URL = checkInTitle.In(user.Locale), checkInBody.In(user.Locale), "/log"
	case kindMorningSummary:
		summary, err := p.summaries.Morning(ctx, user, now)
		if err != nil || summary.Empty {
			return nil, affirmation, err
		}
		text.Title, text.Body = summary.Title, summary.Short
		if shown := summary.ShortAffirmation(); shown != nil {
			affirmation = shown.ID
		}
	case kindWeeklySummary:
		summary, err := p.summaries.Weekly(ctx, user, now)
		if err != nil || summary.Empty {
			return nil, affirmation, err
		}
		text.Title, text.Body = summary.Title, summary.Short
	default:
		return nil, affirmation, fmt.Errorf("unknown kind of notification %q", due.kind)
	}
	return text, affirmation, nil
}

// urgencyOf lets a reminder wake a sleeping phone. A summary can wait until it is used.
func urgencyOf(kind string) webpush.Urgency {
	if kind == kindCheckIn {
		return webpush.UrgencyHigh
	}
	return webpush.UrgencyNormal
}

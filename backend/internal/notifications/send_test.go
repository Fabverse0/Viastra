package notifications

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/summaries"
)

// content stands in for the modules that know what to say.
type content struct {
	mu        sync.Mutex
	morning   summaries.Morning
	weekly    summaries.Weekly
	checkedIn map[pgtype.UUID]string // The day that was written.
	broken    map[pgtype.UUID]bool
	shown     []pgtype.UUID
	writing   func() // Runs while a morning summary is written.
}

func newContent() *content {
	c := &content{checkedIn: map[pgtype.UUID]string{}, broken: map[pgtype.UUID]bool{}}
	c.morning.Title, c.morning.Short = "Pagi", "Tiga tugas menunggu."
	c.weekly.Title, c.weekly.Short = "Minggu lalu", "Tujuh tugas selesai."
	return c
}

var errBroken = errors.New("broken")

func (c *content) Morning(_ context.Context, user auth.User, _ time.Time) (summaries.Morning, error) {
	if c.writing != nil {
		c.writing()
	}
	if c.broken[user.ID] {
		return summaries.Morning{}, errBroken
	}
	return c.morning, nil
}

func (c *content) Weekly(context.Context, auth.User, time.Time) (summaries.Weekly, error) {
	return c.weekly, nil
}

func (c *content) CheckedIn(_ context.Context, userID pgtype.UUID, date time.Time) (bool, error) {
	return c.checkedIn[userID] == date.Format(time.DateOnly), nil
}

func (c *content) RecordShown(_ context.Context, _, affirmationID pgtype.UUID, _ time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.shown = append(c.shown, affirmationID)
	return nil
}

// at sets the clock to a time in Jakarta, where users live by default.
func (a *pushApp) at(t *testing.T, value string) {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	if a.now, err = time.ParseInLocation("2006-01-02 15:04", value, loc); err != nil {
		t.Fatal(err)
	}
}

// wanting signs a user in on a new browser and switches the notifications on.
func (a *pushApp) wanting(t *testing.T, name string) (token string, b browser) {
	t.Helper()
	token, b = a.signIn(t, name), newBrowser(t, name)
	a.register(t, token, b, http.StatusCreated)
	if status, body := a.request(t, token, http.MethodPatch, settingsPath, `{"webPushEnabled":true}`, ""); status != http.StatusOK {
		t.Fatalf("switch on = %d %s", status, body)
	}
	return token, b
}

func (a *pushApp) run(t *testing.T) {
	t.Helper()
	if err := a.push.SendDue(t.Context()); err != nil {
		t.Errorf("SendDue() = %v", err)
	}
}

func (a *pushApp) wantSent(t *testing.T, when string, want ...browser) {
	t.Helper()
	endpoints := []string{}
	for _, b := range want {
		endpoints = append(endpoints, b.endpoint)
	}
	slices.Sort(endpoints)
	if got := a.services.take(); !slices.Equal(got, endpoints) {
		t.Errorf("%s: sent to %q, want %q", when, got, endpoints)
	}
}

// 2027-01-05 is a Tuesday, and 2027-01-11 a Monday.
func TestSendDueSendsEachKindOncePerDay(t *testing.T) {
	a := newPushApp(t)
	_, b := a.wanting(t, "owner")

	a.at(t, "2027-01-05 06:29")
	a.run(t)
	a.wantSent(t, "early")
	a.at(t, "2027-01-05 06:40")
	a.run(t)
	if len(a.services.received) != 1 {
		t.Fatalf("messages = %d, want 1", len(a.services.received))
	}
	r := a.services.received[0]
	if ttl, urgency, topic := r.Header.Get("TTL"), r.Header.Get("Urgency"), r.Header.Get("Topic"); ttl != "10200" || urgency != "normal" || topic != "morning_summary" {
		t.Errorf("TTL = %s, Urgency = %s, Topic = %s", ttl, urgency, topic)
	}
	want := payload{Title: "Pagi", Body: "Tiga tugas menunggu.", Tag: "morning_summary:2027-01-05", URL: "/", Lang: "id"}
	if got := b.read(t, a.services.bodies[0]); got != want {
		t.Errorf("message = %+v, want %+v", got, want)
	}
	a.services.take()
	a.run(t)
	a.wantSent(t, "again")

	a.at(t, "2027-01-05 21:00")
	a.run(t)
	if len(a.services.bodies) != 1 {
		t.Fatalf("messages in the evening = %d, want 1", len(a.services.bodies))
	}
	if urgency := a.services.received[0].Header.Get("Urgency"); urgency != "high" {
		t.Errorf("urgency of a reminder = %s", urgency)
	}
	got := b.read(t, a.services.bodies[0])
	if got.Title != "Check-in harian" || got.URL != "/log" || got.Tag != "check_in:2027-01-05" {
		t.Errorf("message = %+v", got)
	}
	a.wantSent(t, "evening", b)
	a.run(t)
	a.wantSent(t, "evening again")

	a.at(t, "2027-01-06 07:00")
	a.run(t)
	a.wantSent(t, "the next day", b)
	a.at(t, "2027-01-11 07:00")
	a.run(t)
	a.wantSent(t, "Monday, with the weekly summary", b, b)
	if n := a.count(t, "notification_deliveries WHERE outcome = 'sent' AND channel = 'web_push'"); n != 5 {
		t.Errorf("deliveries = %d, want 5", n)
	}
}

func TestSendDueKeepsQuietHours(t *testing.T) {
	a := newPushApp(t)
	token, b := a.wanting(t, "owner")
	a.request(t, token, http.MethodPatch, settingsPath, `{"checkInTime":"21:30","quietHours":{"start":"22:00","end":"07:00"}}`, "")
	a.at(t, "2027-01-05 22:00")
	a.run(t)
	a.at(t, "2027-01-06 06:45")
	a.run(t)
	a.wantSent(t, "quiet")
	a.at(t, "2027-01-06 07:00")
	a.run(t)
	a.wantSent(t, "the summary once it is over", b)
}

func TestSendDueWithNothingToSay(t *testing.T) {
	a := newPushApp(t)
	a.wanting(t, "owner")
	owner := userID(t, a, "owner")
	a.content.morning.Empty, a.content.weekly.Empty = true, true
	a.content.checkedIn[owner] = "2027-01-11"
	for _, now := range []string{"2027-01-11 06:30", "2027-01-11 21:00"} {
		a.at(t, now)
		a.run(t)
	}
	// It is decided for the day.
	a.content.morning.Empty = false
	delete(a.content.checkedIn, owner)
	for _, now := range []string{"2027-01-11 07:00", "2027-01-11 21:30"} {
		a.at(t, now)
		a.run(t)
	}
	a.wantSent(t, "all day")
	if n := a.count(t, "notification_deliveries WHERE outcome = 'nothing_to_say'"); n != 3 {
		t.Errorf("deliveries without a message = %d, want 3", n)
	}
}

func TestSendDueOnlyToThoseWhoWantIt(t *testing.T) {
	a := newPushApp(t)
	a.at(t, "2027-01-05 07:00")
	a.register(t, a.signIn(t, "other"), newBrowser(t, "never-asked"), http.StatusCreated)
	off, _ := a.wanting(t, "third")
	a.request(t, off, http.MethodPatch, settingsPath, `{"webPushEnabled":false}`, "")
	_, b := a.wanting(t, "owner")
	a.run(t)
	a.wantSent(t, "morning", b)
}

func TestSendDueForgetsDevicesOfEndedSessions(t *testing.T) {
	for name, end := range map[string]func(*testing.T, *pushApp, string){
		"signed out": func(t *testing.T, a *pushApp, token string) {
			if err := a.auth.SignOut(t.Context(), token); err != nil {
				t.Fatal(err)
			}
		},
		"expired": func(t *testing.T, a *pushApp, _ string) {
			a.exec(t, "UPDATE sessions SET expires_at = now() WHERE user_id = $1", userID(t, a, "owner"))
		},
		"archived": func(t *testing.T, a *pushApp, _ string) {
			a.exec(t, "UPDATE users SET archived_at = now() WHERE google_id = 'owner'")
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newPushApp(t)
			token, _ := a.wanting(t, "owner")
			_, other := a.wanting(t, "other")
			end(t, a, token)
			a.at(t, "2027-01-05 07:00")
			a.run(t)
			a.wantSent(t, "morning", other)
			if n := a.count(t, "push_subscriptions"); n != 1 {
				t.Errorf("devices = %d, want 1", n)
			}
		})
	}
}

func TestSendDueAfterFailures(t *testing.T) {
	a := newPushApp(t)
	_, first := a.wanting(t, "owner")
	second := newBrowser(t, "second")
	a.register(t, a.signIn(t, "owner"), second, http.StatusCreated)

	// Every device failed for a reason that may pass.
	a.services.answer(first.endpoint, 503)
	a.services.answer(second.endpoint, noConnection)
	a.at(t, "2027-01-05 07:00")
	a.run(t)
	a.wantSent(t, "nothing works", first, second)
	// One device is enough, and the other does not get it later.
	a.services.answer(second.endpoint, 201)
	a.at(t, "2027-01-05 07:30")
	a.run(t)
	a.wantSent(t, "one works", first, second)
	a.run(t)
	a.wantSent(t, "settled")

	// A subscription that is gone, and one that is refused.
	a.services.answer(first.endpoint, 404)
	a.services.answer(second.endpoint, 400)
	a.at(t, "2027-01-06 07:00")
	err := a.push.SendDue(t.Context())
	if err == nil || !strings.Contains(err.Error(), "fcm.googleapis.com refused the push message with status 400") || strings.Contains(err.Error(), second.endpoint) {
		t.Errorf("SendDue() = %v, want a report without the endpoint", err)
	}
	a.wantSent(t, "refused", first, second)
	if n := a.count(t, "notification_deliveries WHERE outcome = 'undeliverable'"); n != 1 {
		t.Errorf("undeliverable = %d, want 1", n)
	}
	a.at(t, "2027-01-06 21:00")
	a.run(t)
	a.wantSent(t, "both are left alone")
	// The fault may have been on this server. It is reported only once.
	a.at(t, "2027-01-07 06:30")
	a.run(t)
	a.wantSent(t, "a refused device is tried again", second)
	a.at(t, "2027-01-07 21:00")
	a.run(t)
	a.wantSent(t, "it was refused again")
	a.services.answer(first.endpoint, 201)
	a.services.answer(second.endpoint, 201)
	a.at(t, "2027-01-08 07:00")
	a.run(t)
	a.wantSent(t, "what is gone is never tried again", second)
	if n := a.count(t, "push_subscriptions WHERE failure IS NULL AND endpoint = $1", second.endpoint); n != 1 {
		t.Error("the device is still marked, although a message arrived")
	}
	if strings.Contains(a.log.String(), first.endpoint) || strings.Contains(a.log.String(), second.endpoint) {
		t.Errorf("the log has an endpoint: %s", a.log)
	}
}

func TestSendDueGoesOnAfterBrokenUsers(t *testing.T) {
	a := newPushApp(t)
	a.wanting(t, "owner")
	a.wanting(t, "other")
	_, third := a.wanting(t, "third")
	a.exec(t, "UPDATE users SET time_zone = 'Mars/Olympus' WHERE google_id = 'owner'")
	a.content.broken[userID(t, a, "other")] = true
	a.at(t, "2027-01-05 07:00")
	if err := a.push.SendDue(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("SendDue() = %v, want the broken summary", err)
	}
	a.wantSent(t, "morning", third)
	// What could not be written is tried again.
	a.content.broken = map[pgtype.UUID]bool{}
	a.run(t)
	if got := a.services.take(); len(got) != 1 {
		t.Errorf("repaired: sent to %q, want one", got)
	}
}

func TestSendDueOnTwoServers(t *testing.T) {
	a := newPushApp(t)
	_, b := a.wanting(t, "owner")
	a.at(t, "2027-01-05 07:00")
	var both sync.WaitGroup
	for range 4 {
		both.Go(func() { a.run(t) })
	}
	both.Wait()
	a.wantSent(t, "together", b)
}

// Two servers may both have seen that nothing was sent yet. Only the claim keeps
// them apart then, so it is tested without the look before it.
func TestClaimIsGivenOnce(t *testing.T) {
	a := newPushApp(t)
	a.wanting(t, "owner")
	a.at(t, "2027-01-05 07:00")
	user := auth.User{ID: userID(t, a, "owner"), Locale: "id"}
	due := notice{kind: kindMorningSummary, day: time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC), until: a.now.Add(time.Hour)}
	first, err := a.push.claim(t.Context(), t.Context(), user, due, a.now)
	if err != nil || first == nil {
		t.Fatalf("first claim = %v, %v", first, err)
	}
	if second, err := a.push.claim(t.Context(), t.Context(), user, due, a.now); err != nil || second != nil {
		t.Errorf("second claim = %v, %v, want none", second, err)
	}
}

func (a *pushApp) wantOutcome(t *testing.T, when, want string) {
	t.Helper()
	if n, all := a.count(t, "notification_deliveries WHERE outcome = $1", want), a.count(t, "notification_deliveries"); n != 1 || all != 1 {
		t.Errorf("%s: %d of %d deliveries are %s, want one", when, n, all, want)
	}
}

func TestSendDueNeverRepeatsWhatMayHaveArrived(t *testing.T) {
	a := newPushApp(t)
	_, first := a.wanting(t, "owner")
	second := newBrowser(t, "second")
	a.register(t, a.signIn(t, "owner"), second, http.StatusCreated)
	a.services.answer(first.endpoint, noAnswer)
	a.services.answer(second.endpoint, 503)
	a.at(t, "2027-01-05 07:00")
	a.run(t)
	a.wantSent(t, "no answer", first, second)
	a.wantOutcome(t, "no answer", "unconfirmed")
	a.services.answer(first.endpoint, 201)
	a.services.answer(second.endpoint, 201)
	a.run(t)
	a.wantSent(t, "again")
}

func TestSendDueCutOff(t *testing.T) {
	for name, tt := range map[string]struct {
		answer  int
		outcome string // Empty if the next run has to send it.
	}{
		"after the message was taken":     {http.StatusCreated, "sent"},
		"while the answer was on its way": {noAnswer, "unconfirmed"},
		"before there was a connection":   {noConnection, ""},
	} {
		t.Run(name, func(t *testing.T) {
			a := newPushApp(t)
			_, b := a.wanting(t, "owner")
			a.at(t, "2027-01-05 07:00")
			ctx, cancel := context.WithCancel(t.Context())
			a.services.before = cancel
			a.services.answer(b.endpoint, tt.answer)
			_ = a.push.SendDue(ctx)
			a.services.before = nil
			a.services.take()
			a.services.answer(b.endpoint, http.StatusCreated)
			if tt.outcome != "" {
				a.wantOutcome(t, "cut off", tt.outcome)
				a.run(t)
				a.wantSent(t, "the next run")
				return
			}
			a.run(t)
			a.wantSent(t, "the next run", b)
		})
	}
}

// Nothing left the server, so the notification must not be lost.
func TestSendDueCutOffBeforeSending(t *testing.T) {
	for name, broken := range map[string]bool{"text was written": false, "text was not written": true} {
		t.Run(name, func(t *testing.T) {
			a := newPushApp(t)
			_, b := a.wanting(t, "owner")
			owner := userID(t, a, "owner")
			a.at(t, "2027-01-05 07:00")
			ctx, cancel := context.WithCancel(t.Context())
			a.content.writing, a.content.broken[owner] = cancel, broken
			if err := a.push.SendDue(ctx); err == nil {
				t.Error("a run that was cut off reports nothing")
			}
			a.wantSent(t, "cut off")
			a.content.writing, a.content.broken[owner] = nil, false
			a.run(t)
			a.wantSent(t, "the next run", b)
		})
	}
}

func TestSendDueLooksAgainBeforeSending(t *testing.T) {
	for name, tt := range map[string]struct {
		meanwhile func(t *testing.T, a *pushApp, token string)
		ttl       string // Empty if nothing may be sent.
	}{
		"signed out": {meanwhile: func(t *testing.T, a *pushApp, token string) {
			if err := a.auth.SignOut(t.Context(), token); err != nil {
				t.Error(err)
			}
		}},
		"an hour went by":       {func(_ *testing.T, a *pushApp, _ string) { a.now = a.now.Add(time.Hour) }, "5400"},
		"it is almost too late": {func(_ *testing.T, a *pushApp, _ string) { a.now = a.now.Add(150*time.Minute - time.Second) }, ""},
		"it is too late":        {func(_ *testing.T, a *pushApp, _ string) { a.now = a.now.Add(5 * time.Hour) }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			a := newPushApp(t)
			token, _ := a.wanting(t, "owner")
			a.at(t, "2027-01-05 07:00")
			a.content.writing = func() { tt.meanwhile(t, a, token) }
			a.run(t)
			if tt.ttl == "" {
				a.wantSent(t, "too late")
				if n := a.count(t, "notification_deliveries"); n != 0 {
					t.Errorf("claims = %d, want none", n)
				}
				return
			}
			if len(a.services.received) != 1 || a.services.received[0].Header.Get("TTL") != tt.ttl {
				t.Errorf("messages = %v, want one with TTL %s", a.services.received, tt.ttl)
			}
		})
	}
}

func TestOutlastingEndsAfterItsParent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parent, end := context.WithCancel(t.Context())
		ctx, cancel := outlasting(parent)
		defer cancel()
		time.Sleep(time.Hour)
		if ctx.Err() != nil {
			t.Error("ended while its parent goes on")
		}
		end()
		time.Sleep(recordLimit - time.Millisecond)
		synctest.Wait()
		if ctx.Err() != nil {
			t.Error("ended too early")
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		if ctx.Err() == nil {
			t.Error("never ends")
		}
	})
}

// One device works and the other was refused earlier the same day.
func TestSendDueWithARejectedDeviceToo(t *testing.T) {
	a := newPushApp(t)
	_, works := a.wanting(t, "owner")
	refused := newBrowser(t, "refused")
	a.register(t, a.signIn(t, "owner"), refused, http.StatusCreated)
	a.at(t, "2027-01-05 07:00")
	a.exec(t, "UPDATE push_subscriptions SET failure = 'rejected', failed_at = $1 WHERE endpoint = $2", a.now.Add(-time.Hour), refused.endpoint)
	a.run(t)
	a.wantSent(t, "morning", works)
}

func TestCheckInAfterMidnightBelongsToTheDayBefore(t *testing.T) {
	a := newPushApp(t)
	token, b := a.wanting(t, "owner")
	owner := userID(t, a, "owner")
	a.request(t, token, http.MethodPatch, settingsPath, `{"checkInTime":"00:30","quietHours":null}`, "")
	a.content.checkedIn[owner] = "2027-01-05"
	a.at(t, "2027-01-06 00:45")
	a.run(t)
	a.wantSent(t, "the day was written")
	a.content.checkedIn[owner] = "2027-01-07"
	a.at(t, "2027-01-07 00:45")
	a.run(t)
	a.wantSent(t, "only the next day was written", b)
}

func TestSendDueRecordsAShownAffirmation(t *testing.T) {
	a := newPushApp(t)
	_, b := a.wanting(t, "owner")
	affirmation := &manifesting.Affirmation{ID: pgtype.UUID{Bytes: [16]byte{9}, Valid: true}, Content: "Aku tenang."}
	a.content.morning.Data.Affirmation = affirmation
	a.at(t, "2027-01-05 07:00")
	a.run(t)
	if len(a.content.shown) != 0 {
		t.Error("the affirmation had its turn, but the message is about tasks")
	}

	// A day with nothing but the affirmation.
	a.content.morning.Short = affirmation.Content
	a.services.answer(b.endpoint, 503)
	a.at(t, "2027-01-06 07:00")
	a.run(t)
	if len(a.content.shown) != 0 {
		t.Error("the affirmation had its turn, but nothing was sent")
	}
	a.services.answer(b.endpoint, 201)
	a.run(t)
	if !slices.Equal(a.content.shown, []pgtype.UUID{affirmation.ID}) {
		t.Errorf("shown = %v, want the affirmation once", a.content.shown)
	}
}

// Users on later pages must get theirs too.
func TestSendDueGoesOverEveryPage(t *testing.T) {
	a := newPushApp(t)
	names := []string{}
	for i := range recipientsPerPage + 1 {
		names = append(names, "user"+string(rune('a'+i)))
	}
	allowed := []string{}
	for _, name := range names {
		allowed = append(allowed, name+"@example.com")
	}
	a.auth = auth.NewService(a.db, allowed)
	a.push.sessions = a.auth
	for _, name := range names {
		a.signIn(t, name)
		id := userID(t, a, name)
		b := newBrowser(t, name)
		a.exec(t, "INSERT INTO notification_settings (user_id, quiet_start, quiet_end, check_in_time, morning_summary_time, telegram_enabled, web_push_enabled) VALUES ($1, '22:00', '06:00', '21:00', '06:30', false, true)", id)
		a.exec(t, `INSERT INTO push_subscriptions (user_id, session_id, endpoint, p256dh, auth_secret, browser, platform)
			SELECT user_id, id, $2, $3, $4, 'chrome', 'windows' FROM sessions WHERE user_id = $1`, id, b.endpoint, b.key.PublicKey().Bytes(), b.secret)
	}
	a.at(t, "2027-01-05 07:00")
	a.run(t)
	if got := a.services.take(); len(got) != len(names) {
		t.Errorf("messages = %d, want %d", len(got), len(names))
	}
}

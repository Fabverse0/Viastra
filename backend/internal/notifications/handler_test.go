package notifications

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const defaultBody = `{"quietHours":{"start":"22:00","end":"06:00"},"checkInTime":"21:00",` +
	`"morningSummaryTime":"06:30","telegramEnabled":false,"webPushEnabled":false}`

type testApp struct {
	db     *pgxpool.Pool
	auth   *auth.Service
	router http.Handler
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	db := dbtest.New(t)
	logger := slog.New(slog.DiscardHandler)
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(db, []string{"owner@example.com", "other@example.com"})
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	authHandler.Register(router)
	NewHandler(NewService(db), logger).Register(router, authHandler.RequireUser)
	return &testApp{db: db, auth: authService, router: router}
}

func (a *testApp) signIn(t *testing.T, name string) string {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (a *testApp) request(t *testing.T, token, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, settingsPath, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Cookie", "viastra_session="+token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

// want checks a successful response against the whole body, so that a missing or
// renamed member fails.
func (a *testApp) want(t *testing.T, token, method, body, want string) {
	t.Helper()
	rec := a.request(t, token, method, body)
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Errorf("%s %s = %d %s, want %s", method, body, rec.Code, got, want)
	}
}

func (a *testApp) wantError(t *testing.T, token, method, body string, status int, code string) {
	t.Helper()
	rec := a.request(t, token, method, body)
	var got map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != status || got["error"] != code {
		t.Errorf("%s %q = %d %s, want %d %s", method, body, rec.Code, rec.Body, status, code)
	}
}

func (a *testApp) wantRows(t *testing.T, want int) {
	t.Helper()
	var got int
	if err := a.db.QueryRow(t.Context(), "SELECT count(*) FROM notification_settings").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("rows = %d, want %d", got, want)
	}
}

func TestRequiresSession(t *testing.T) {
	a := newTestApp(t)
	for _, method := range []string{http.MethodGet, http.MethodPatch} {
		a.wantError(t, "", method, `{"telegramEnabled":true}`, http.StatusUnauthorized, "unauthenticated")
		a.wantError(t, "wrong", method, `{"telegramEnabled":true}`, http.StatusUnauthorized, "unauthenticated")
	}
	a.wantRows(t, 0)
}

func TestReadingAndEmptyPatchCreateNothing(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	a.want(t, token, http.MethodGet, "", defaultBody)
	a.want(t, token, http.MethodPatch, `{}`, defaultBody)
	a.wantRows(t, 0)
}

func TestFirstPatchStartsFromTheDefaults(t *testing.T) {
	tests := map[string]string{
		`{"telegramEnabled":true}`: `{"quietHours":{"start":"22:00","end":"06:00"},"checkInTime":"21:00",` +
			`"morningSummaryTime":"06:30","telegramEnabled":true,"webPushEnabled":false}`,
		`{"quietHours":null}`: `{"quietHours":null,"checkInTime":"21:00",` +
			`"morningSummaryTime":"06:30","telegramEnabled":false,"webPushEnabled":false}`,
		`{"morningSummaryTime":null}`: `{"quietHours":{"start":"22:00","end":"06:00"},"checkInTime":"21:00",` +
			`"morningSummaryTime":null,"telegramEnabled":false,"webPushEnabled":false}`,
	}
	for body, want := range tests {
		a := newTestApp(t)
		token := a.signIn(t, "owner")
		a.want(t, token, http.MethodPatch, body, want)
		a.want(t, token, http.MethodGet, "", want)
		a.wantRows(t, 1)
	}
}

func TestPartialPatchKeepsOtherFields(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	a.want(t, token, http.MethodPatch,
		`{"quietHours":{"start":"00:00","end":"23:59"},"checkInTime":"00:00","morningSummaryTime":"23:59",`+
			`"telegramEnabled":true,"webPushEnabled":true}`,
		`{"quietHours":{"start":"00:00","end":"23:59"},"checkInTime":"00:00",`+
			`"morningSummaryTime":"23:59","telegramEnabled":true,"webPushEnabled":true}`)

	// Each step changes one member of the previous result.
	steps := []struct{ patch, want string }{
		{`{"checkInTime":"20:15"}`, `{"quietHours":{"start":"00:00","end":"23:59"},"checkInTime":"20:15",` +
			`"morningSummaryTime":"23:59","telegramEnabled":true,"webPushEnabled":true}`},
		{`{"quietHours":{"start":"23:30","end":"05:45"}}`, `{"quietHours":{"start":"23:30","end":"05:45"},"checkInTime":"20:15",` +
			`"morningSummaryTime":"23:59","telegramEnabled":true,"webPushEnabled":true}`},
		{`{"telegramEnabled":false}`, `{"quietHours":{"start":"23:30","end":"05:45"},"checkInTime":"20:15",` +
			`"morningSummaryTime":"23:59","telegramEnabled":false,"webPushEnabled":true}`},
		{`{"morningSummaryTime":null}`, `{"quietHours":{"start":"23:30","end":"05:45"},"checkInTime":"20:15",` +
			`"morningSummaryTime":null,"telegramEnabled":false,"webPushEnabled":true}`},
		{`{"quietHours":null}`, `{"quietHours":null,"checkInTime":"20:15",` +
			`"morningSummaryTime":null,"telegramEnabled":false,"webPushEnabled":true}`},
		{`{"webPushEnabled":false}`, `{"quietHours":null,"checkInTime":"20:15",` +
			`"morningSummaryTime":null,"telegramEnabled":false,"webPushEnabled":false}`},
		{`{}`, `{"quietHours":null,"checkInTime":"20:15",` +
			`"morningSummaryTime":null,"telegramEnabled":false,"webPushEnabled":false}`},
	}
	for _, step := range steps {
		a.want(t, token, http.MethodPatch, step.patch, step.want)
		a.want(t, token, http.MethodGet, "", step.want)
	}
	a.wantRows(t, 1)
}

func TestInvalidPatchChangesNothing(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")

	badTimes := []string{"", "9:00", "24:00", "12:60", "12:5", "1200", "12.00", "12:00 ", " 12:00", "12:00:00", "-1:00", "aa:bb"}
	for _, bad := range badTimes {
		for field, code := range map[string]string{
			"checkInTime":        "invalid_check_in_time",
			"morningSummaryTime": "invalid_morning_summary_time",
		} {
			a.wantError(t, token, http.MethodPatch, `{"`+field+`":"`+bad+`"}`, http.StatusUnprocessableEntity, code)
		}
		a.wantError(t, token, http.MethodPatch, `{"quietHours":{"start":"`+bad+`","end":"06:00"}}`, http.StatusUnprocessableEntity, "invalid_quiet_hours")
		a.wantError(t, token, http.MethodPatch, `{"quietHours":{"start":"22:00","end":"`+bad+`"}}`, http.StatusUnprocessableEntity, "invalid_quiet_hours")
	}
	for _, body := range []string{
		`{"quietHours":{"start":"22:00","end":"22:00"}}`,
		`{"quietHours":{"start":"22:00"}}`,
		`{"quietHours":{}}`,
		// A valid field must not be saved when another one is refused.
		`{"telegramEnabled":true,"quietHours":{"end":"06:00"}}`,
	} {
		a.wantError(t, token, http.MethodPatch, body, http.StatusUnprocessableEntity, "invalid_quiet_hours")
	}
	for _, body := range []string{
		``, `null`, `[]`,
		`{"checkInTime":null}`,
		`{"telegramEnabled":null}`,
		`{"webPushEnabled":null}`,
		`{"telegramEnabled":"true"}`,
		`{"checkInTime":2100}`,
		`{"quietHours":"22:00"}`,
		`{"quietHours":{"start":null,"end":1}}`,
		`{"quietHours":{"start":"22:00","end":"06:00","days":7}}`,
		`{"quietHours":{"Start":"22:00","end":"06:00"}}`,
		`{"userId":"0199f1a2-0000-7000-8000-000000000000"}`,
	} {
		a.wantError(t, token, http.MethodPatch, body, http.StatusBadRequest, "invalid_json")
	}
	a.wantRows(t, 0)
}

func TestSettingsArePerUser(t *testing.T) {
	a := newTestApp(t)
	mine, theirs := a.signIn(t, "owner"), a.signIn(t, "other")
	const changed = `{"quietHours":null,"checkInTime":"19:00",` +
		`"morningSummaryTime":"06:30","telegramEnabled":true,"webPushEnabled":false}`

	a.want(t, mine, http.MethodPatch, `{"quietHours":null,"checkInTime":"19:00","telegramEnabled":true}`, changed)
	a.want(t, theirs, http.MethodGet, "", defaultBody)
	a.want(t, theirs, http.MethodPatch, `{"webPushEnabled":true}`,
		`{"quietHours":{"start":"22:00","end":"06:00"},"checkInTime":"21:00",`+
			`"morningSummaryTime":"06:30","telegramEnabled":false,"webPushEnabled":true}`)
	a.want(t, mine, http.MethodGet, "", changed)
	a.wantRows(t, 2)
}

// Every round starts without a row, so it also covers two first patches.
func TestConcurrentPatchesKeepEveryField(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	bodies := []string{
		`{"quietHours":{"start":"23:00","end":"05:00"}}`,
		`{"checkInTime":"20:00"}`,
		`{"morningSummaryTime":"07:00"}`,
		`{"telegramEnabled":true}`,
		`{"webPushEnabled":true}`,
	}
	const want = `{"quietHours":{"start":"23:00","end":"05:00"},"checkInTime":"20:00",` +
		`"morningSummaryTime":"07:00","telegramEnabled":true,"webPushEnabled":true}`
	for range 10 {
		if _, err := a.db.Exec(t.Context(), "DELETE FROM notification_settings"); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for _, body := range bodies {
			wg.Go(func() {
				if rec := a.request(t, token, http.MethodPatch, body); rec.Code != http.StatusOK {
					t.Errorf("PATCH %s = %d %s", body, rec.Code, rec.Body)
				}
			})
		}
		wg.Wait()
		a.want(t, token, http.MethodGet, "", want)
	}
}

func TestDeletingTheUserRemovesTheSettings(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	a.request(t, token, http.MethodPatch, `{"telegramEnabled":true}`)
	a.wantRows(t, 1)
	if _, err := a.db.Exec(t.Context(), "DELETE FROM users"); err != nil {
		t.Fatal(err)
	}
	a.wantRows(t, 0)
}

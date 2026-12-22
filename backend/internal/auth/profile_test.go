package auth

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func (a *app) patchMe(client *http.Client, body string) (int, map[string]any) {
	a.t.Helper()
	req, err := http.NewRequestWithContext(a.t.Context(), http.MethodPatch, a.url+"/api/me", strings.NewReader(body))
	if err != nil {
		a.t.Fatalf("build request: %v", err)
	}
	res, err := client.Do(req)
	if err != nil {
		a.t.Errorf("PATCH /api/me: %v", err)
		return 0, nil
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		a.t.Errorf("read response: %v", err)
	}
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return res.StatusCode, decoded
}

func (a *app) wantProfile(client *http.Client, timeZone, locale string) {
	a.t.Helper()
	code, _, me := a.do(client, http.MethodGet, "/api/me")
	if code != http.StatusOK || me["timeZone"] != timeZone || me["locale"] != locale {
		a.t.Errorf("GET /api/me = %d %v, want %s and %s", code, me, timeZone, locale)
	}
}

func TestPatchProfile(t *testing.T) {
	a := newApp(t)
	client := a.browser()
	if code, body := a.patchMe(client, `{"locale":"en"}`); code != http.StatusUnauthorized || body["error"] != "unauthenticated" {
		t.Errorf("PATCH without a session = %d %v", code, body)
	}
	a.signIn(client)
	_, _, before := a.do(client, http.MethodGet, "/api/me")

	a.exec("UPDATE users SET updated_at = '2000-01-01'")
	code, body := a.patchMe(client, `{}`)
	if code != http.StatusOK || body["timeZone"] != "Asia/Jakarta" || body["locale"] != "id" {
		t.Errorf("empty patch = %d %v", code, body)
	}
	if a.count("SELECT count(*) FROM users WHERE updated_at = '2000-01-01'") != 1 {
		t.Error("empty patch wrote to the user")
	}

	code, body = a.patchMe(client, `{"timeZone":"Asia/Jayapura"}`)
	if code != http.StatusOK || body["timeZone"] != "Asia/Jayapura" || body["locale"] != "id" {
		t.Errorf("time zone patch = %d %v", code, body)
	}
	for _, key := range []string{"id", "email", "name"} {
		if body[key] != before[key] {
			t.Errorf("%s = %v, want %v", key, body[key], before[key])
		}
	}
	if len(body) != len(before) {
		t.Errorf("PATCH returned %v, want the shape of %v", body, before)
	}
	code, body = a.patchMe(client, `{"locale":"en"}`)
	if code != http.StatusOK || body["timeZone"] != "Asia/Jayapura" || body["locale"] != "en" {
		t.Errorf("locale patch = %d %v", code, body)
	}
	a.wantProfile(client, "Asia/Jayapura", "en")

	// Asia/Calcutta is a former name that some browsers still report.
	for _, name := range []string{"UTC", "Etc/GMT-7", "Asia/Calcutta", "America/Argentina/Buenos_Aires", "America/Port-au-Prince"} {
		if code, body := a.patchMe(client, `{"timeZone":"`+name+`"}`); code != http.StatusOK || body["timeZone"] != name {
			t.Errorf("time zone %s = %d %v", name, code, body)
		}
	}
}

func TestPatchProfileRefusesInvalidInput(t *testing.T) {
	a := newApp(t)
	client := a.browser()
	a.signIn(client)

	type refusal struct {
		body string
		code int
		want string
	}
	var tests []refusal
	for _, name := range []string{
		"", "Local", "Factory", "localtime", "posixrules", "posix/Asia/Jakarta", "right/Asia/Jakarta",
		"Asia/Nowhere", "asia/jakarta", "ASIA/JAKARTA", "utc", "+07:00", "Asia/Jakarta ",
		"/Asia/Jakarta", "./Asia/Jakarta", "../Asia/Jakarta", "Asia/../Asia/Jakarta",
		"Asia//Jakarta", "Asia/Jakarta/", `Asia\Jakarta`, "Asia/Jakarta\x00",
	} {
		encoded, err := json.Marshal(map[string]string{"timeZone": name})
		if err != nil {
			t.Fatal(err)
		}
		tests = append(tests, refusal{string(encoded), http.StatusUnprocessableEntity, "invalid_time_zone"})
	}
	for _, locale := range []string{"", "ID", "fr", "en-US"} {
		tests = append(tests, refusal{`{"locale":"` + locale + `"}`, http.StatusUnprocessableEntity, "invalid_locale"})
	}
	tests = append(tests,
		// A valid field must not be saved when another one is refused.
		refusal{`{"timeZone":"UTC","locale":"fr"}`, http.StatusUnprocessableEntity, "invalid_locale"},
		refusal{`{"timeZone":"Local","locale":"en"}`, http.StatusUnprocessableEntity, "invalid_time_zone"},
		refusal{``, http.StatusBadRequest, "invalid_json"},
		refusal{`null`, http.StatusBadRequest, "invalid_json"},
		refusal{`{"timeZone":null}`, http.StatusBadRequest, "invalid_json"},
		refusal{`{"locale":null}`, http.StatusBadRequest, "invalid_json"},
		refusal{`{"locale":1}`, http.StatusBadRequest, "invalid_json"},
		refusal{`{"email":"second@example.com"}`, http.StatusBadRequest, "invalid_json"},
	)
	for _, tt := range tests {
		if code, body := a.patchMe(client, tt.body); code != tt.code || body["error"] != tt.want {
			t.Errorf("PATCH %q = %d %v, want %d %s", tt.body, code, body, tt.code, tt.want)
		}
	}
	a.wantProfile(client, "Asia/Jakarta", "id")
}

func TestProfileIsPerUserAndSurvivesSigningInAgain(t *testing.T) {
	a := newApp(t)
	mine := a.browser()
	a.signIn(mine)
	a.google.claims["sub"], a.google.claims["email"] = "google-2", secondEmail
	theirs := a.browser()
	a.signIn(theirs)

	if code, body := a.patchMe(mine, `{"timeZone":"Europe/London","locale":"en"}`); code != http.StatusOK {
		t.Fatalf("patch = %d %v", code, body)
	}
	a.wantProfile(mine, "Europe/London", "en")
	a.wantProfile(theirs, "Asia/Jakarta", "id")

	a.google.claims["sub"], a.google.claims["email"] = "google-1", allowedEmail
	a.google.claims["name"] = "New Name"
	again := a.browser()
	a.signIn(again)
	a.wantProfile(again, "Europe/London", "en")
}

func TestConcurrentProfilePatchesKeepBothFields(t *testing.T) {
	a := newApp(t)
	client := a.browser()
	a.signIn(client)

	for range 10 {
		a.exec("UPDATE users SET time_zone = 'Asia/Jakarta', locale = 'id'")
		var wg sync.WaitGroup
		for _, body := range []string{`{"timeZone":"Europe/London"}`, `{"locale":"en"}`} {
			wg.Go(func() {
				if code, response := a.patchMe(client, body); code != http.StatusOK {
					t.Errorf("PATCH %s = %d %v", body, code, response)
				}
			})
		}
		wg.Wait()
		a.wantProfile(client, "Europe/London", "en")
	}
}

// The test database may lack these files, so the HTTP test alone would not
// notice a missing check.
func TestReservedTimeZone(t *testing.T) {
	for _, name := range []string{"Factory", "localtime", "posixrules", "posix/Asia/Jakarta", "right/Asia/Jakarta"} {
		if !reservedTimeZone(name) {
			t.Errorf("%s is not reserved", name)
		}
	}
	if reservedTimeZone("Asia/Jakarta") {
		t.Error("Asia/Jakarta is reserved")
	}
}

func TestUpdateProfileOfArchivedUser(t *testing.T) {
	a := newApp(t)
	a.signIn(a.browser())
	service := NewService(a.db, nil)
	row := a.db.QueryRow(t.Context(), "UPDATE users SET archived_at = now() RETURNING id")
	var user User
	if err := row.Scan(&user.ID); err != nil {
		t.Fatal(err)
	}
	var input profileInput
	if err := json.Unmarshal([]byte(`{"locale":"en"}`), &input); err != nil {
		t.Fatal(err)
	}
	if _, err := service.updateProfile(t.Context(), user, input); !errors.Is(err, ErrNoSession) {
		t.Errorf("update of an archived user = %v, want ErrNoSession", err)
	}
}

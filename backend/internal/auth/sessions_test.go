package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
)

func TestActiveUsersFollowsTheRulesOfRequireUser(t *testing.T) {
	db := dbtest.New(t)
	service := NewService(db, []string{allowedEmail, "other@example.com"})
	handler := NewHandler(service, nil, "http://localhost:5173", slog.New(slog.DiscardHandler))
	signIn := func(googleID, email string) (*http.Request, pgtype.UUID) {
		t.Helper()
		token, err := service.SignIn(t.Context(), Identity{GoogleID: googleID, Email: email, Name: googleID})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		r.Header.Set("Cookie", sessionCookie+"="+token)
		id, err := handler.SessionID(r)
		if err != nil || !id.Valid {
			t.Fatalf("SessionID() = %v, %v", id, err)
		}
		return r, id
	}
	end := func(sql string) func(string) {
		return func(string) {
			if _, err := db.Exec(t.Context(), sql); err != nil {
				t.Fatal(err)
			}
		}
	}

	_, other := signIn("other", "other@example.com")
	for _, tt := range []struct {
		name  string
		end   func(token string)
		again string
	}{
		{"signed out", func(token string) { _ = service.SignOut(t.Context(), token) }, ""},
		{"signed out everywhere", end(`UPDATE sessions SET revoked_at = now() WHERE user_id = (SELECT id FROM users WHERE google_id = 'me')`), ""},
		{"expired", end(`UPDATE sessions SET expires_at = now() WHERE user_id = (SELECT id FROM users WHERE google_id = 'me')`), ""},
		{"archived", end(`UPDATE users SET archived_at = now() WHERE google_id = 'me'`), `UPDATE users SET archived_at = NULL`},
		{"email no longer allowed", func(string) { service.allowedEmails = []string{"other@example.com"} }, ""},
	} {
		service.allowedEmails = []string{allowedEmail, "other@example.com"}
		r, id := signIn("me", allowedEmail)
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			t.Fatal(err)
		}
		users, err := service.ActiveUsers(t.Context(), []pgtype.UUID{id, other, {Valid: true}})
		if err != nil || len(users) != 2 || users[id].Email != allowedEmail || users[other].Email != "other@example.com" {
			t.Fatalf("%s: before = %+v, %v", tt.name, users, err)
		}
		tt.end(cookie.Value)
		users, err = service.ActiveUsers(t.Context(), []pgtype.UUID{id, other})
		if _, active := users[id]; err != nil || active || len(users) != 1 {
			t.Errorf("%s: after = %+v, %v, want only the other user", tt.name, users, err)
		}
		if _, err := handler.SessionID(r); !errors.Is(err, ErrNoSession) {
			t.Errorf("%s: SessionID() error = %v, want ErrNoSession", tt.name, err)
		}
		if tt.again != "" {
			end(tt.again)("")
		}
	}

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if users, err := service.ActiveUsers(cancelled, []pgtype.UUID{other}); err == nil {
		t.Errorf("ActiveUsers() that cannot ask the database = %v, want an error", users)
	}
}

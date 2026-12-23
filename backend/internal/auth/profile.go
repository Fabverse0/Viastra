package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth/authdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// A profileError is a refused profile change. Its text is the code sent to the client.
type profileError string

func (e profileError) Error() string { return string(e) }

const (
	errInvalidTimeZone profileError = "invalid_time_zone"
	errInvalidLocale   profileError = "invalid_locale"
)

type profileInput struct {
	TimeZone request.Field[string] `json:"timeZone"`
	Locale   request.Field[string] `json:"locale"`
}

func (h *Handler) patchMe(w http.ResponseWriter, r *http.Request) {
	var input profileInput
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	user, err := h.service.updateProfile(r.Context(), CurrentUser(r.Context()), input)
	if refused, ok := errors.AsType[profileError](err); ok {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(refused))
		return
	}
	if errors.Is(err, ErrNoSession) {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "update profile", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, user)
}

// updateProfile changes the sent fields and returns the user as now stored.
func (s *Service) updateProfile(ctx context.Context, user User, input profileInput) (User, error) {
	if !input.TimeZone.Set && !input.Locale.Set {
		return user, nil
	}
	if input.Locale.Set && !validLocale(input.Locale.Value) {
		return User{}, errInvalidLocale
	}
	if input.TimeZone.Set {
		valid, err := validTimeZone(ctx, s.queries, input.TimeZone.Value)
		if err != nil {
			return User{}, fmt.Errorf("check time zone: %w", err)
		}
		if !valid {
			return User{}, errInvalidTimeZone
		}
	}
	row, err := s.queries.UpdateProfile(ctx, authdb.UpdateProfileParams{
		ID:       user.ID,
		TimeZone: pgtype.Text{String: input.TimeZone.Value, Valid: input.TimeZone.Set},
		Locale:   pgtype.Text{String: input.Locale.Value, Valid: input.Locale.Set},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSession // The account was archived during this request.
	}
	if err != nil {
		return User{}, fmt.Errorf("update user: %w", err)
	}
	return toUser(row), nil
}

func validLocale(locale string) bool { return locale == "id" || locale == "en" }

// validTimeZone reports whether name is an IANA zone that both the application
// and the database know, spelled exactly. See ADR 0008.
func validTimeZone(ctx context.Context, q *authdb.Queries, name string) (bool, error) {
	if _, ok := loadTimeZone(name); !ok {
		return false, nil
	}
	return q.TimeZoneExists(ctx, name)
}

// loadTimeZone is the half of validTimeZone that needs no database. Days are computed
// in Go, so Go has to load the zone as well.
func loadTimeZone(name string) (*time.Location, bool) {
	if reservedTimeZone(name) {
		return nil, false
	}
	loc, err := time.LoadLocation(name)
	return loc, err == nil
}

// reservedTimeZone reports whether a zone file name depends on how a server is
// set up, or means that no zone was set, rather than naming a place.
func reservedTimeZone(name string) bool {
	return name == "Factory" || name == "localtime" || name == "posixrules" ||
		strings.HasPrefix(name, "posix/") || strings.HasPrefix(name, "right/")
}

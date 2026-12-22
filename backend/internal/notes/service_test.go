package notes

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
)

func TestCreateInTx(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	var userID pgtype.UUID
	if err := a.db.QueryRow(t.Context(), "SELECT id FROM users").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	service := NewService(a.db)

	for _, commit := range []bool{false, true} {
		tx, err := a.db.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		id, err := service.CreateInTx(t.Context(), tx, auth.User{ID: userID}, "  Judul  ", " isi\nbaris dua ")
		if err != nil {
			t.Fatal(err)
		}
		if !commit {
			if err := tx.Rollback(t.Context()); err != nil {
				t.Fatal(err)
			}
			wantTitles(t, a.list(t, token, nil))
			continue
		}
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		note := a.get(t, token, Note{ID: id})
		if note.Title != "Judul" || note.Body != " isi\nbaris dua " || string(note.Frontmatter) != "{}" {
			t.Fatalf("note = %+v", note)
		}
	}
}

func TestCreateInTxRefusesInvalidInput(t *testing.T) {
	a := newTestApp(t)
	service := NewService(a.db)
	for name, tt := range map[string]struct {
		title, content string
		want           error
	}{
		"empty title":      {" ", "", errInvalidTitle},
		"multi-line title": {"a\nb", "", errInvalidTitle},
		"long content":     {"a", strings.Repeat("a", maxBodyBytes+1), errInvalidBody},
	} {
		t.Run(name, func(t *testing.T) {
			tx, err := a.db.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(t.Context()) }()
			_, err = service.CreateInTx(t.Context(), tx, auth.User{ID: pgtype.UUID{Valid: true}}, tt.title, tt.content)
			if !errors.Is(err, ErrInvalidInput) || !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

package areas

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
)

func TestCleanName(t *testing.T) {
	if name, ok := CleanName("  Health  "); !ok || name != "Health" {
		t.Errorf("name = %q, %v", name, ok)
	}
	for _, refused := range []string{"", "   ", "a\nb", "a\x00b", strings.Repeat("a", 51)} {
		if _, ok := CleanName(refused); ok {
			t.Errorf("accepted %q", refused)
		}
	}
}

func TestCreateAndFindInTx(t *testing.T) {
	pool := dbtest.New(t)
	users := auth.NewService(pool, []string{"owner@example.com", "other@example.com"})
	signIn := func(name string) auth.User {
		token, err := users.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
		if err != nil {
			t.Fatal(err)
		}
		user, _, err := users.Authenticate(t.Context(), token)
		if err != nil {
			t.Fatal(err)
		}
		return user
	}
	owner, other := signIn("owner"), signIn("other")
	service := NewService(pool, nil)

	err := service.WithLock(t.Context(), owner.ID, func(tx pgx.Tx) error {
		ctx := t.Context()
		// Running twice must not repeat the defaults.
		for range 2 {
			if err := service.EnsureDefaults(ctx, tx, owner.ID, "en"); err != nil {
				return err
			}
		}
		if _, found, err := service.FindByName(ctx, tx, owner.ID, "  career "); err != nil || !found {
			t.Errorf("default area not found: %v, %v", found, err)
		}
		created, err := service.CreateInTx(ctx, tx, owner.ID, " Travel ")
		if err != nil {
			return err
		}
		if created.Name != "Travel" || created.Color != "gray" || created.Icon != "circle" {
			t.Errorf("created = %+v", created)
		}
		var position int
		if err := tx.QueryRow(ctx, "SELECT position FROM areas WHERE id = $1", created.ID).Scan(&position); err != nil {
			return err
		}
		if position != 8 {
			t.Errorf("position = %d, want the end of the order", position)
		}
		if _, found, err := service.FindByName(ctx, tx, other.ID, "Travel"); err != nil || found {
			t.Errorf("found another user's area: %v, %v", found, err)
		}
		if _, err := service.CreateInTx(ctx, tx, owner.ID, ""); !errors.Is(err, errInvalidName) {
			t.Errorf("empty name: %v", err)
		}

		if _, err := tx.Exec(ctx, "UPDATE areas SET archived_at = now() WHERE id = $1", created.ID); err != nil {
			return err
		}
		archived, found, err := service.FindByName(ctx, tx, owner.ID, "travel")
		if err != nil || !found || archived.ArchivedAt == nil {
			t.Errorf("archived = %+v, %v, %v", archived, found, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

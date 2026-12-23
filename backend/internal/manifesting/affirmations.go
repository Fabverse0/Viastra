package manifesting

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
)

type Affirmation struct {
	ID         pgtype.UUID `json:"id"`
	Content    string      `json:"content"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"updatedAt"`
	ArchivedAt *time.Time  `json:"archivedAt"`
}

// A DailyAffirmation has no affirmation while the user has none.
type DailyAffirmation struct {
	Date        string       `json:"date"`
	Affirmation *Affirmation `json:"affirmation"`
}

func affirmationFromRow(row manifestingdb.Affirmation) Affirmation {
	return Affirmation{
		ID: row.ID, Content: row.Content, CreatedAt: row.CreatedAt.Time.UTC(),
		UpdatedAt: row.UpdatedAt.Time.UTC(), ArchivedAt: optionalTime(row.ArchivedAt),
	}
}

// todaysAffirmation remembers what it shows, so that the same one stays until the
// next day and every affirmation gets its turn, however many are added meanwhile.
func (s *Service) todaysAffirmation(ctx context.Context, user auth.User) (DailyAffirmation, error) {
	now := s.now()
	date, start, row, err := s.pickAffirmation(ctx, user, now)
	if err != nil {
		return DailyAffirmation{}, err
	}
	daily := DailyAffirmation{Date: date.Format(time.DateOnly)}
	if row == nil {
		return daily, nil
	}
	if !row.LastShownAt.Valid || row.LastShownAt.Time.Before(start) {
		if err := s.queries.MarkAffirmationShown(ctx, manifestingdb.MarkAffirmationShownParams{
			UserID: user.ID, ID: row.ID, Now: pgTime(now),
		}); err != nil {
			return DailyAffirmation{}, err
		}
	}
	affirmation := affirmationFromRow(*row)
	daily.Affirmation = &affirmation
	return daily, nil
}

// PeekAffirmation is the affirmation of the user's day at an instant, the one the
// app shows that day. It does not record a turn. It is nil when the user has none.
func (s *Service) PeekAffirmation(ctx context.Context, user auth.User, at time.Time) (*Affirmation, error) {
	_, _, row, err := s.pickAffirmation(ctx, user, at)
	if err != nil || row == nil {
		return nil, err
	}
	affirmation := affirmationFromRow(*row)
	return &affirmation, nil
}

// pickAffirmation returns the user's day at an instant, when it began, and its
// affirmation, which is nil when there is none.
func (s *Service) pickAffirmation(ctx context.Context, user auth.User, at time.Time) (date, start time.Time, row *manifestingdb.Affirmation, err error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return date, start, nil, fmt.Errorf("load time zone: %w", err)
	}
	date = day.Of(at, loc)
	start, _ = day.Range(date, loc)
	picked, err := s.queries.GetTodaysAffirmation(ctx, manifestingdb.GetTodaysAffirmationParams{UserID: user.ID, DayStart: pgTime(start)})
	if errors.Is(err, pgx.ErrNoRows) {
		return date, start, nil, nil
	}
	if err != nil {
		return date, start, nil, err
	}
	return date, start, &picked, nil
}

func (s *Service) listAffirmations(ctx context.Context, userID pgtype.UUID, archived bool) ([]Affirmation, error) {
	rows, err := s.queries.ListAffirmations(ctx, manifestingdb.ListAffirmationsParams{UserID: userID, Archived: archived})
	affirmations := make([]Affirmation, 0, len(rows))
	for _, row := range rows {
		affirmations = append(affirmations, affirmationFromRow(row))
	}
	return affirmations, err
}

func (s *Service) getAffirmation(ctx context.Context, userID, id pgtype.UUID) (Affirmation, error) {
	row, err := s.queries.GetAffirmation(ctx, manifestingdb.GetAffirmationParams{UserID: userID, ID: id})
	return affirmationFromRow(row), notFound(err)
}

func (s *Service) createAffirmation(ctx context.Context, userID pgtype.UUID, input affirmationInput) (Affirmation, error) {
	content, err := cleanContent(input.Content.Value)
	if err != nil {
		return Affirmation{}, err
	}
	row, err := s.queries.CreateAffirmation(ctx, manifestingdb.CreateAffirmationParams{
		UserID: userID, Content: content, CreatedAt: pgTime(s.now()),
	})
	return affirmationFromRow(row), err
}

func (s *Service) patchAffirmation(ctx context.Context, userID, id pgtype.UUID, input affirmationPatch) (Affirmation, error) {
	if !input.Content.Set && !input.Archived.Set {
		return s.getAffirmation(ctx, userID, id)
	}
	params := manifestingdb.UpdateAffirmationParams{UserID: userID, ID: id, Archived: optionalBool(input.Archived)}
	if input.Content.Set {
		content, err := cleanContent(input.Content.Value)
		if err != nil {
			return Affirmation{}, err
		}
		params.Content = pgtype.Text{String: content, Valid: true}
	}
	row, err := s.queries.UpdateAffirmation(ctx, params)
	return affirmationFromRow(row), notFound(err)
}
